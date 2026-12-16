package collectorscenario

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jalsol/everett/examples/collector/product"
	"github.com/jalsol/everett/scenario"
)

const FinishSync = "finish-sync"

// Session starts a collector with A queued and sync paused at batch
// preparation when holds are enabled.
type Session struct {
	runner  *scenario.Runner
	syncOp  *scenario.Operation
	batch   scenario.Event
	choices []string
	probed  bool
}

func Begin(ctx context.Context, holds bool) (*Session, error) {
	r := scenario.New("collector")
	peer := &controlledPeer{}
	if err := register(r, product.New(peer), peer); err != nil {
		return nil, err
	}
	r.EnableHolds(holds)
	session := &Session{runner: r, choices: []string{Collect, FinishSync}}
	if err := session.prepare(ctx); err != nil {
		return nil, errors.Join(err, session.Close(context.WithoutCancel(ctx)))
	}
	return session, nil
}

func (s *Session) prepare(ctx context.Context) error {
	r := s.runner
	if err := s.collect(ctx, "A"); err != nil {
		return err
	}
	op, err := r.Start(Sync, "")
	if err != nil {
		return err
	}
	s.syncOp = op
	s.batch, err = r.Await(ctx, op, Prepared, 1)
	if err == nil && !s.batch.Held {
		err = s.join(ctx, op)
	}
	return err
}

func (s *Session) Enabled() []string { return slices.Clone(s.choices) }

func (s *Session) Choose(ctx context.Context, action string) error {
	index := slices.Index(s.choices, action)
	if index < 0 {
		return fmt.Errorf("action %q unavailable", action)
	}
	switch action {
	case Collect:
		if err := s.collect(ctx, "B"); err != nil {
			return err
		}
	case FinishSync:
		r := s.runner
		if s.batch.Held {
			if err := r.Release(s.syncOp, s.batch.Occurrence); err != nil {
				return err
			}
			if err := s.join(ctx, s.syncOp); err != nil {
				return err
			}
		}
	}
	s.choices = slices.Delete(s.choices, index, index+1)
	return nil
}

func (s *Session) collect(ctx context.Context, record string) error {
	op, err := s.runner.Start(Collect, record)
	if err != nil {
		return err
	}
	return s.join(ctx, op)
}

func (s *Session) join(ctx context.Context, op *scenario.Operation) error {
	result, err := s.runner.Join(ctx, op)
	return errors.Join(err, result.Err)
}

func (s *Session) Observe() scenario.Observation {
	return s.runner.Observe()
}

// Probe runs the last full sync after both decisions have joined.
func (s *Session) Probe(ctx context.Context) scenario.Verdict {
	if len(s.choices) != 0 || s.probed {
		return scenario.Verdict{Property: Guarantee, Trigger: WindowClosed, Status: scenario.Inconclusive,
			Detail: "the follow-up sync requires a complete, unprobed history"}
	}
	s.probed = true
	op, err := s.runner.Start(FollowUp, "")
	if err == nil {
		err = s.join(ctx, op)
	}
	if err != nil {
		return scenario.Verdict{Property: Guarantee, Trigger: WindowClosed, Status: scenario.Inconclusive,
			Detail: fmt.Sprintf("follow-up sync failed: %v", err)}
	}
	verdict, _ := CheckPreservation(s.Observe())
	return verdict
}

func (s *Session) Close(ctx context.Context) error {
	return s.runner.Teardown(ctx)
}
