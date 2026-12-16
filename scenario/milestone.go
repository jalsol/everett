package scenario

import (
	"context"
	"errors"
	"fmt"
	"maps"
)

// Occurrence identifies a specific milestone on one operation.
type Occurrence struct {
	Operation ID
	Name      string
	Number    int
}

type milestone struct {
	event   Event
	release chan struct{}
}

// EnableHolds applies to checkpoints announced after this call.
func (r *Runner) EnableHolds(enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.holds = enabled
}

// Emit records a passive milestone.
func (op *Operation) Emit(name string) error {
	_, err := op.announce(name, false, nil)
	return err
}

// Checkpoint records a milestone and waits for release if holds are enabled.
func (op *Operation) Checkpoint(name string) error {
	release, err := op.announce(name, true, nil)
	if err != nil || release == nil {
		return err
	}
	select {
	case <-release:
		return op.ctx.Err()
	case <-op.ctx.Done():
		return op.ctx.Err()
	}
}

// EmitFields records a passive event with an immutable copy of its fields.
func (op *Operation) EmitFields(name string, fields map[string]string) error {
	_, err := op.announce(name, false, fields)
	return err
}

func (op *Operation) announce(name string, cooperative bool, fields map[string]string) (<-chan struct{}, error) {
	r := op.runner
	r.mu.Lock()
	defer r.mu.Unlock()
	if name == "" {
		return nil, errors.New("milestone requires a name")
	}
	if err := op.ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-op.done:
		return nil, errors.New("operation already terminated")
	default:
	}
	entries := op.milestones[name]
	entry := milestone{event: r.record(Event{
		Occurrence:   Occurrence{op.id, name, len(entries) + 1},
		Kind:         "milestone",
		Fields:       maps.Clone(fields),
		Predecessors: []uint64{op.last},
		Held:         cooperative && r.holds,
	})}
	op.last = entry.event.Sequence
	if entry.event.Held {
		entry.release = make(chan struct{})
	}
	op.milestones[name] = append(entries, entry)
	close(op.changed)
	op.changed = make(chan struct{})
	return entry.release, nil
}

func (r *Runner) Await(ctx context.Context, op *Operation, name string, number int) (Event, error) {
	if op == nil || op.runner != r || number <= 0 || name == "" {
		return Event{}, errors.New("invalid milestone occurrence")
	}
	ctx, cancel := r.waitContext(ctx)
	defer cancel()
	for {
		r.mu.Lock()
		entries := op.milestones[name]
		if len(entries) >= number {
			event := entries[number-1].event
			r.mu.Unlock()
			return copyEvent(event), nil
		}
		hold, blocked := op.blockingHold()
		changed := op.changed
		select {
		case <-op.done:
			r.mu.Unlock()
			return Event{}, fmt.Errorf("operation terminated before %s occurrence %d", name, number)
		default:
		}
		r.mu.Unlock()
		if blocked {
			return Event{}, fmt.Errorf("%w: await requires releasing %+v", ErrDeadlock, hold)
		}
		select {
		case <-changed:
		case <-op.done:
		case <-ctx.Done():
			return Event{}, waitError(ctx.Err())
		}
	}
}

func (r *Runner) Release(op *Operation, occurrence Occurrence) error {
	if op == nil || op.runner != r || op.id != occurrence.Operation || occurrence.Number <= 0 {
		return errors.New("invalid hold occurrence")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case <-op.done:
		return errors.New("operation already terminated")
	default:
	}
	entries := op.milestones[occurrence.Name]
	if len(entries) < occurrence.Number || entries[occurrence.Number-1].release == nil {
		return errors.New("no active hold for occurrence")
	}
	entry := &entries[occurrence.Number-1]
	op.last = r.record(Event{Kind: "release", Occurrence: occurrence, Predecessors: []uint64{entry.event.Sequence}}).Sequence
	close(entry.release)
	entry.release = nil
	return nil
}

// blockingHold returns the earliest active hold. The caller holds the runner mutex.
func (op *Operation) blockingHold() (Occurrence, bool) {
	var first Event
	for _, entries := range op.milestones {
		for _, entry := range entries {
			if entry.release != nil && (first.Sequence == 0 || entry.event.Sequence < first.Sequence) {
				first = entry.event
			}
		}
	}
	return first.Occurrence, first.Sequence != 0
}
