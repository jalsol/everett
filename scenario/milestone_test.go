package scenario

import (
	"context"
	"testing"
)

func TestCheckpointOccurrences(t *testing.T) {
	r := New("collector")
	announced := make(chan struct{}, 1)
	if err := r.Register("sync", Action{Run: func(_ context.Context, op *Operation, _ string) error {
		if err := op.Emit("started"); err != nil {
			return err
		}
		select {
		case announced <- struct{}{}:
		default:
		}
		for range 2 {
			if err := op.Checkpoint("batch"); err != nil {
				return err
			}
		}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	r.EnableHolds(true)
	op, err := r.Start("sync", "")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Cancel(op)
	<-announced
	passive, err := r.Await(t.Context(), op, "started", 1)
	if err != nil || passive.Held {
		t.Fatalf("late passive waiter: %+v, %v", passive, err)
	}
	var previous Occurrence
	for number := 1; number <= 2; number++ {
		event, err := r.Await(t.Context(), op, "batch", number)
		if err != nil || !event.Held || event.Occurrence.Number != number {
			t.Fatalf("checkpoint %d: %+v, %v", number, event, err)
		}
		if number == 2 && r.Release(op, previous) == nil {
			t.Fatal("first occurrence was released twice")
		}
		previous = event.Occurrence
		if err := r.Release(op, previous); err != nil {
			t.Fatal(err)
		}
	}
	if result, err := r.Join(t.Context(), op); err != nil || result.Err != nil {
		t.Fatalf("join: %+v, %v", result, err)
	}
	if r.Release(op, previous) == nil {
		t.Fatal("released a completed operation")
	}

	r.EnableHolds(false)
	// Passive operation can finish before its checkpoints are awaited.
	op, err = r.Start("sync", "")
	if err != nil {
		t.Fatal(err)
	}
	if result, err := r.Join(t.Context(), op); err != nil || result.Err != nil {
		t.Fatalf("passive join: %+v, %v", result, err)
	}
	event, err := r.Await(t.Context(), op, "batch", 2)
	if err != nil || event.Held {
		t.Fatalf("late second occurrence: %+v, %v", event, err)
	}
}
