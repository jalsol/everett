package collectorscenario

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jalsol/everett/scenario"
)

type rejectingCollector struct {
	err error
}

func (c rejectingCollector) Collect(_ context.Context, record string) error {
	if record == "B" {
		return c.err
	}
	return nil
}

func (rejectingCollector) Sync(context.Context) error { return nil }

func TestOnlySuccessfulCollectRecordsAcceptance(t *testing.T) {
	rejected := errors.New("collection rejected")
	r := scenario.New("collector")
	if err := register(r, rejectingCollector{rejected}, &controlledPeer{}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Teardown(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	for _, record := range []string{"A", "B"} {
		op, err := r.Start(Collect, record)
		if err != nil {
			t.Fatal(err)
		}
		result, err := r.Join(t.Context(), op)
		if err != nil || (record == "B" && !errors.Is(result.Err, rejected)) ||
			(record == "A" && result.Err != nil) {
			t.Fatalf("collect %s: %+v, %v", record, result, err)
		}
	}
	var records []string
	for _, event := range r.Observe().Events {
		if event.Occurrence.Name == Accepted {
			records = append(records, event.Fields["record"])
		}
	}
	if !slices.Equal(records, []string{"A"}) {
		t.Fatalf("accepted records = %v", records)
	}
}

func TestPeerCapturesImmutableBatch(t *testing.T) {
	r := scenario.New("collector")
	r.EnableHolds(true)
	defer r.Teardown(t.Context())
	batch := []string{"A"}
	peer := &controlledPeer{}
	if err := r.Register(Sync, scenario.Action{Run: func(ctx context.Context, op *scenario.Operation, _ string) error {
		peer.op = op
		return peer.Upload(ctx, batch)
	}}); err != nil {
		t.Fatal(err)
	}
	op, err := r.Start(Sync, "")
	if err != nil {
		t.Fatal(err)
	}
	held, err := r.Await(t.Context(), op, Prepared, 1)
	if err != nil || !held.Held {
		t.Fatalf("await = %+v, %v", held, err)
	}
	batch[0] = "modified"
	if err := r.Release(op, held.Occurrence); err != nil {
		t.Fatal(err)
	}
	if result, err := r.Join(t.Context(), op); err != nil || result.Err != nil {
		t.Fatalf("join = %+v, %v", result, err)
	}
	for _, event := range r.Observe().Events {
		if event.Occurrence.Name == Acknowledged && event.Fields["records"] == `["A"]` {
			return
		}
	}
	t.Fatal("acknowledgment did not record the original batch")
}

func TestAcknowledgmentBoundary(t *testing.T) {
	for _, tc := range []struct {
		name  string
		holds bool
		first string
	}{
		{"collect first", true, Collect},
		{"finish first", true, FinishSync},
		{"holds disabled", false, Collect},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := beginTestSession(t, tc.holds)
			actions := s.Enabled()
			if tc.first == FinishSync {
				actions[0], actions[1] = actions[1], actions[0]
			}
			for _, action := range actions {
				if err := s.Choose(t.Context(), action); err != nil {
					t.Fatal(err)
				}
			}
			var accepted, acknowledged, completed uint64
			for _, event := range s.Observe().Events {
				switch {
				case event.Kind == "milestone" && event.Occurrence.Name == Prepared && event.Held != tc.holds:
					t.Fatalf("prepared event held = %v", event.Held)
				case event.Occurrence.Name == Accepted && event.Fields["record"] == "B":
					accepted = event.Sequence
				case event.Occurrence.Name == Acknowledged:
					if event.Fields["records"] != `["A"]` {
						t.Fatalf("first sync acknowledged %v", event.Fields)
					}
					acknowledged = event.Sequence
				case event.Occurrence.Name == Completed:
					completed = event.Sequence
				}
			}
			wantOverlap := tc.holds && tc.first == Collect
			if accepted == 0 || acknowledged == 0 || completed <= acknowledged || (accepted < completed) != wantOverlap {
				t.Fatalf("acceptance %d, acknowledgment %d, completion %d", accepted, acknowledged, completed)
			}
		})
	}
}

func TestCloseCancelsHeldUpload(t *testing.T) {
	s := beginTestSession(t, true)
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if result, err := s.runner.Join(t.Context(), s.syncOp); err != nil || !errors.Is(result.Err, context.Canceled) {
		t.Fatalf("join = %+v, %v", result, err)
	}
	for _, event := range s.Observe().Events {
		if event.Occurrence.Name == Acknowledged || event.Occurrence.Name == Completed {
			t.Fatalf("canceled upload emitted %+v", event)
		}
	}
}

func beginTestSession(t *testing.T, holds bool) *Session {
	t.Helper()
	s, err := Begin(t.Context(), holds)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return s
}

func TestPreservationUsesFollowUpUploads(t *testing.T) {
	for _, tc := range []struct {
		first    string
		want     scenario.Status
		affected []string
	}{
		{Collect, scenario.Violation, []string{"B"}},
		{FinishSync, scenario.Satisfied, nil},
	} {
		t.Run(tc.first, func(t *testing.T) {
			s := beginTestSession(t, true)
			if verdict := s.Probe(t.Context()); verdict.Status != scenario.Inconclusive {
				t.Fatalf("probe at frontier = %+v", verdict)
			}
			for _, event := range s.Observe().Events {
				if event.Occurrence.Name == FollowUp {
					t.Fatal("frontier started a follow-up sync")
				}
			}
			if err := s.Choose(t.Context(), tc.first); err != nil {
				t.Fatal(err)
			}
			if err := s.Choose(t.Context(), s.Enabled()[0]); err != nil {
				t.Fatal(err)
			}
			verdict := s.Probe(t.Context())
			if verdict.Status != tc.want || !slices.Equal(verdict.Affected, tc.affected) ||
				verdict.TriggerSequence == 0 || len(verdict.Evidence) == 0 {
				t.Fatalf("probe verdict = %+v", verdict)
			}
			trace := s.Observe()
			trace.Events = trace.Events[:len(trace.Events)-2]
			if got, _ := CheckPreservation(trace); got.Status != scenario.Inconclusive || got.TriggerSequence != 0 {
				t.Fatalf("truncated observation = %+v", got)
			}
		})
	}
}

func TestSuccessfulEmptyObservation(t *testing.T) {
	s := beginTestSession(t, true)
	if err := s.Choose(t.Context(), FinishSync); err != nil {
		t.Fatal(err)
	}
	// There is no second writer in this case. A was already acknowledged,
	// so the follow-up should succeed with no upload and no outstanding record.
	s.choices = nil
	if got := s.Probe(t.Context()); got.Status != scenario.Satisfied || got.TriggerSequence == 0 {
		t.Fatalf("empty observation = %+v", got)
	}
	var opened bool
	for _, event := range s.Observe().Events {
		opened = opened || event.Occurrence.Name == WindowOpened
		if opened && event.Occurrence.Name == Uploaded {
			t.Fatalf("empty sync uploaded %v", event.Fields)
		}
	}
}

type probeCollector struct {
	run func(context.Context) error
}

func (probeCollector) Collect(context.Context, string) error { return nil }
func (c probeCollector) Sync(ctx context.Context) error      { return c.run(ctx) }

func TestFailedAndTimedOutObservations(t *testing.T) {
	for _, tc := range []struct {
		name   string
		detail string
		run    func(context.Context) error
	}{
		{"failure", "peer unavailable", func(context.Context) error { return errors.New("peer unavailable") }},
		{"timeout", "deadline exceeded", func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := scenario.New("collector")
			if err := register(r, probeCollector{tc.run}, &controlledPeer{}); err != nil {
				t.Fatal(err)
			}
			s := &Session{runner: r}
			defer s.Close(t.Context())
			ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
			defer cancel()
			verdict := s.Probe(ctx)
			if verdict.Status != scenario.Inconclusive || verdict.TriggerSequence != 0 ||
				!strings.Contains(verdict.Detail, tc.detail) {
				t.Fatalf("probe = %+v", verdict)
			}
			if got, _ := CheckPreservation(s.Observe()); got.Status != scenario.Inconclusive {
				t.Fatalf("observation = %+v", got)
			}
		})
	}
}
