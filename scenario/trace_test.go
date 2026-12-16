package scenario

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestTraceOnlyUsesExplicitCausality(t *testing.T) {
	r := New("collector")
	r.now = func() time.Time { return r.started }
	r.EnableHolds(true)
	if err := r.Register("work", Action{Run: func(_ context.Context, op *Operation, _ string) error {
		if err := op.Checkpoint("held"); err != nil {
			return err
		}
		return op.Emit("resumed")
	}}); err != nil {
		t.Fatal(err)
	}
	defer r.Teardown(t.Context())
	left, err := r.Start("work", "")
	if err != nil {
		t.Fatal(err)
	}
	right, err := r.Start("work", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []*Operation{left, right} {
		held, err := r.Await(t.Context(), op, "held", 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Release(op, held.Occurrence); err != nil {
			t.Fatal(err)
		}
		if result, err := r.Join(t.Context(), op); err != nil || result.Err != nil {
			t.Fatalf("join: %+v, %v", result, err)
		}
	}
	var last = make(map[ID]uint64)
	for _, event := range r.Observe().Events {
		id := event.Occurrence.Operation
		if event.At != 0 {
			t.Fatalf("clock did not hold steady: %+v", event)
		}
		if before := last[id]; before != 0 && !slices.Equal(event.Predecessors, []uint64{before}) {
			t.Fatalf("wrong causal link for %+v, expected %d", event, before)
		}
		last[id] = event.Sequence
	}
}
