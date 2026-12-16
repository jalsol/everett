package scenario

import (
	"context"
	"errors"
	"fmt"
)

type RestartMode uint8

const (
	Graceful RestartMode = iota + 1
	Crash
)

var ErrInterrupted = errors.New("operation interrupted by device crash")

// Restart transitions the device using the supplied adapter while the runner
// stays alive. Graceful restart first drains canceled operations. Crash
// interrupts their handles immediately and ignores their late completions.
func (r *Runner) Restart(ctx context.Context, mode RestartMode, device func(context.Context, RestartMode) error) error {
	if (mode != Graceful && mode != Crash) || device == nil {
		return errors.New("restart requires a valid mode and device adapter")
	}
	ctx, cancel := r.waitContext(ctx)
	defer cancel()
	r.mu.Lock()
	if r.closed || r.restarting {
		r.mu.Unlock()
		return errors.New("scenario is closed or restarting")
	}
	r.restarting = true
	var active []*Operation
	for _, op := range r.active {
		if op.id.Epoch != r.epoch {
			continue
		}
		active = append(active, op)
		if mode == Crash {
			op.result.Interrupted = true
			op.result.Err = ErrInterrupted
			r.finish(op, "interrupt")
		} else {
			op.result.CancelRequested = true
		}
		r.stopOperation(op)
	}
	r.mu.Unlock()

	var err error
	if mode == Graceful {
		err = waitForOperations(ctx, active)
	}
	if err == nil {
		err = device(ctx, mode)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.restarting = false
	if err != nil {
		r.closed = true
		return fmt.Errorf("device restart: %w", err)
	}
	r.epoch++
	r.next = 0
	name := "graceful"
	if mode == Crash {
		name = "crash"
	}
	r.record(Event{Kind: "restart", Occurrence: Occurrence{Operation: ID{Machine: r.machine, Epoch: r.epoch}, Name: name}})
	return nil
}
