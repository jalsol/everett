package scenario

import (
	"slices"
	"time"
)

// Event separates observed sequence from explicit causal predecessors.
type Event struct {
	Kind         string
	Occurrence   Occurrence
	Sequence     uint64
	At           time.Duration
	Held         bool
	Predecessors []uint64
}

type Observation struct {
	Events []Event
}

// Observe returns the journal through the current coordinator boundary.
func (r *Runner) Observe() Observation {
	r.mu.Lock()
	defer r.mu.Unlock()
	events := make([]Event, len(r.trace))
	for i, event := range r.trace {
		events[i] = copyEvent(event)
	}
	return Observation{Events: events}
}

func copyEvent(event Event) Event {
	event.Predecessors = slices.Clone(event.Predecessors)
	return event
}

// record and finish run with the coordinator mutex held.
func (r *Runner) record(event Event) Event {
	event.Sequence = uint64(len(r.trace) + 1)
	event.At = r.now().Sub(r.started)
	r.trace = append(r.trace, event)
	return event
}

func (r *Runner) finish(op *Operation, kind string) {
	op.terminal = r.record(Event{Kind: kind, Occurrence: Occurrence{Operation: op.id}, Predecessors: []uint64{op.last}}).Sequence
	close(op.done)
}
