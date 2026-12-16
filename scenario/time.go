package scenario

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrDeadlock     = errors.New("scenario deadlock")
	ErrInconclusive = errors.New("coordination inconclusive")
)

// SetWaitLimit sets the maximum duration of subsequent waits. GoSim executes
// these ordinary Go timers on its virtual clock.
func (r *Runner) SetWaitLimit(duration time.Duration) error {
	if duration <= 0 {
		return errors.New("wait limit must be positive")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.waitLimit = duration
	return nil
}

func (r *Runner) waitContext(ctx context.Context) (context.Context, context.CancelFunc) {
	r.mu.Lock()
	limit := r.waitLimit
	r.mu.Unlock()
	return context.WithTimeout(ctx, limit)
}

func waitError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", ErrInconclusive, err)
	}
	return err
}

// AdvanceTime waits on the scenario clock while operations continue.
func (r *Runner) AdvanceTime(ctx context.Context, duration time.Duration) error {
	if duration < 0 {
		return errors.New("cannot advance time by a negative duration")
	}
	if duration == 0 {
		return nil
	}
	ctx, cancel := r.waitContext(ctx)
	defer cancel()
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return waitError(ctx.Err())
	}
}

// Teardown rejects subsequent starts, cancels outstanding work and releases
// every hold before waiting for ownership to be returned by the actions.
func (r *Runner) Teardown(ctx context.Context) error {
	ctx, cancel := r.waitContext(ctx)
	defer cancel()
	r.mu.Lock()
	r.closed = true
	active := make([]*Operation, 0, len(r.active))
	for _, op := range r.active {
		if !op.result.Interrupted {
			op.result.CancelRequested = true
			r.stopOperation(op)
		}
		active = append(active, op)
	}
	r.mu.Unlock()
	return waitForOperations(ctx, active)
}

func (r *Runner) stopOperation(op *Operation) {
	op.cancel()
	for _, entries := range op.milestones {
		for i := range entries {
			if entries[i].release != nil {
				close(entries[i].release)
				entries[i].release = nil
			}
		}
	}
}

func waitForOperations(ctx context.Context, active []*Operation) error {
	for _, op := range active {
		select {
		case <-op.returned:
		case <-ctx.Done():
			return waitError(ctx.Err())
		}
	}
	return nil
}
