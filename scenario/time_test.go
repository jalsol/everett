package scenario

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBoundedCoordination(t *testing.T) {
	r := New("collector")
	r.EnableHolds(true)
	if err := r.Register("held", Action{Run: func(_ context.Context, op *Operation, _ string) error {
		return op.Checkpoint("batch")
	}}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register("waiting", Action{Run: func(ctx context.Context, _ *Operation, _ string) error {
		<-ctx.Done()
		return ctx.Err()
	}}); err != nil {
		t.Fatal(err)
	}
	defer r.Teardown(t.Context())
	held, err := r.Start("held", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Await(t.Context(), held, "batch", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Join(t.Context(), held); !errors.Is(err, ErrDeadlock) {
		t.Fatalf("held join: %v", err)
	}
	waiting, err := r.Start("waiting", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SetWaitLimit(10 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Join(t.Context(), waiting); !errors.Is(err, ErrInconclusive) {
		t.Fatalf("unexplained timeout: %v", err)
	}
	if err := r.Teardown(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, op := range []*Operation{held, waiting} {
		if result, err := r.Join(t.Context(), op); err != nil || !result.CancelRequested {
			t.Fatalf("work survived teardown: %+v, %v", result, err)
		}
	}
}
