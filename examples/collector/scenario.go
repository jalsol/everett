package collector

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jalsol/everett/scenario"
)

const (
	CollectB   = "collect-b"
	FinishSync = "finish-sync"
)

// Trial starts with A queued and sync paused at batch preparation when holds
// are enabled. The caller chooses when to collect B and when to finish sync.
type Trial struct {
	fixture *Fixture
	syncOp  *scenario.Operation
	batch   scenario.Event
	enabled []string
}

func Begin(ctx context.Context, faulty, holds bool) (*Trial, error) {
	f, err := New(faulty, holds)
	if err != nil {
		return nil, err
	}
	trial := &Trial{fixture: f, enabled: []string{CollectB, FinishSync}}
	if err := trial.prepare(ctx); err != nil {
		return nil, errors.Join(err, trial.Close(ctx))
	}
	return trial, nil
}

func (s *Trial) prepare(ctx context.Context) error {
	r := s.fixture.Runner
	if err := s.collect(ctx, "A"); err != nil {
		return err
	}
	op, err := r.Start(Sync, "")
	if err != nil {
		return err
	}
	s.syncOp = op
	s.batch, err = r.Await(ctx, op, Prepared, 1)
	return err
}

func (s *Trial) Enabled() []string { return slices.Clone(s.enabled) }

func (s *Trial) Choose(ctx context.Context, action string) error {
	index := slices.Index(s.enabled, action)
	if index < 0 {
		return fmt.Errorf("action %q unavailable", action)
	}
	switch action {
	case CollectB:
		if err := s.collect(ctx, "B"); err != nil {
			return err
		}
	case FinishSync:
		r := s.fixture.Runner
		if s.batch.Held {
			if err := r.Release(s.syncOp, s.batch.Occurrence); err != nil {
				return err
			}
		}
		if err := s.join(ctx, s.syncOp); err != nil {
			return err
		}
	}
	s.enabled = slices.Delete(s.enabled, index, index+1)
	return nil
}

func (s *Trial) collect(ctx context.Context, record string) error {
	op, err := s.fixture.Runner.Start(Collect, record)
	if err != nil {
		return err
	}
	return s.join(ctx, op)
}

func (s *Trial) join(ctx context.Context, op *scenario.Operation) error {
	result, err := s.fixture.Runner.Join(ctx, op)
	return errors.Join(err, result.Err)
}

func (s *Trial) Observe() scenario.Observation {
	return s.fixture.Runner.Observe(s.fixture.Queue)
}

func CheckPreservation(state scenario.Observation) scenario.Verdict {
	check := scenario.HistoricalCheck{
		Name: Guarantee, Trigger: Completed, Commit: Committed, Acknowledgment: Acknowledged,
		Records: scenario.View{Component: "queue", Name: "records"},
	}
	return check.Evaluate(state)
}

func (s *Trial) Close(ctx context.Context) error {
	return s.fixture.Runner.Teardown(ctx)
}
