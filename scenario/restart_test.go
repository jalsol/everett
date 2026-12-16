package scenario

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestRestartEpochs(t *testing.T) {
	r := New("collector")
	r.EnableHolds(true)
	var monitor Obligations
	monitor.Commit("B")
	reached, late := make(chan struct{}), make(chan struct{})
	defer r.Teardown(t.Context())
	if err := r.Register("sync", Action{Run: func(ctx context.Context, op *Operation, which string) error {
		if which == "old" {
			err := op.Checkpoint("batch")
			<-late
			return err
		}
		close(reached)
		<-ctx.Done()
		return ctx.Err()
	}}); err != nil {
		t.Fatal(err)
	}
	old, err := r.Start("sync", "old")
	if err != nil {
		t.Fatal(err)
	}
	var released bool
	defer func() {
		if !released {
			close(late)
		}
	}()
	event, err := r.Await(t.Context(), old, "batch", 1)
	if err != nil {
		t.Fatal(err)
	}
	var modes []RestartMode
	device := func(_ context.Context, mode RestartMode) error {
		modes = append(modes, mode)
		return nil
	}
	if err := r.Restart(t.Context(), Crash, device); err != nil {
		t.Fatal(err)
	}
	if result, err := r.Join(t.Context(), old); err != nil || !result.Interrupted || !errors.Is(result.Err, ErrInterrupted) {
		t.Fatalf("old result: %+v, %v", result, err)
	}
	current, err := r.Start("sync", "new")
	if err != nil {
		t.Fatal(err)
	}
	<-reached
	if old.ID().Number != current.ID().Number || old.ID().Epoch+1 != current.ID().Epoch {
		t.Fatalf("operation identities: %+v / %+v", old.ID(), current.ID())
	}
	if err := r.Release(current, event.Occurrence); err == nil {
		t.Fatal("new operation accepted an old occurrence")
	}
	close(late)
	released = true
	<-old.returned
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Join(ctx, current); !errors.Is(err, context.Canceled) {
		t.Fatalf("old completion unblocked current operation: %v", err)
	}
	if err := r.Restart(t.Context(), Graceful, device); err != nil {
		t.Fatal(err)
	}
	if result, err := r.Join(t.Context(), current); err != nil || result.Interrupted || !result.CancelRequested {
		t.Fatalf("graceful result: %+v, %v", result, err)
	}
	if !slices.Equal(modes, []RestartMode{Crash, Graceful}) || !slices.Equal(monitor.Pending(), []string{"B"}) {
		t.Fatalf("device modes %v, obligations %v", modes, monitor.Pending())
	}
}
