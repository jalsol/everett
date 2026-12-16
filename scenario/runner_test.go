package scenario

import (
	"context"
	"errors"
	"testing"
)

func TestOperationLifecycle(t *testing.T) {
	runner := New("collector")
	started, canceled, finish := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer close(finish)
	if err := runner.Register("collect", Action{
		Available: func(arg string) bool { return arg == "B" },
		Run: func(ctx context.Context, _ *Operation, _ string) error {
			close(started)
			<-ctx.Done()
			close(canceled)
			<-finish
			return ctx.Err()
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Start("collect", "A"); err == nil {
		t.Fatal("unavailable action started")
	}
	op, err := runner.Start("collect", "B")
	if err != nil {
		t.Fatal(err)
	}
	<-started
	if err := runner.Cancel(op); err != nil {
		t.Fatal(err)
	}
	<-canceled
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := runner.Join(ctx, op); !errors.Is(err, context.Canceled) {
		t.Fatalf("join returned before termination: %v", err)
	}
	finish <- struct{}{}
	result, err := runner.Join(t.Context(), op)
	if err != nil || !result.CancelRequested || !errors.Is(result.Err, context.Canceled) {
		t.Fatalf("result %+v, error %v", result, err)
	}
	if op.ID() != (ID{Machine: "collector", Epoch: 1, Number: 1}) {
		t.Fatalf("unexpected handle: %+v", op.ID())
	}
}
