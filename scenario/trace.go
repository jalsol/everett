package scenario

import (
	"maps"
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
	Fields       map[string]string
}

type Observation struct {
	Events      []Event
	Snapshots   []Snapshot
	Coordinated bool
	Unavailable string
	At          time.Duration
	Boundary    uint64
}

// Observe returns the journal through the current coordinator boundary.
func (r *Runner) Observe(readers ...SnapshotReader) Observation {
	return r.observe(func() ([]Snapshot, error) {
		var snapshots []Snapshot
		for _, read := range readers {
			snapshot, err := read()
			if err != nil {
				return nil, err
			}
			snapshots = append(snapshots, copySnapshot(snapshot))
		}
		return snapshots, nil
	}, false)
}

func (r *Runner) ObserveCoordinated(read func() ([]Snapshot, error)) Observation {
	return r.observe(read, true)
}

func (r *Runner) observe(read func() ([]Snapshot, error), coordinated bool) Observation {
	snapshots, err := read()
	copies := make([]Snapshot, len(snapshots))
	for i, snapshot := range snapshots {
		copies[i] = copySnapshot(snapshot)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	events := make([]Event, len(r.trace))
	for i, event := range r.trace {
		events[i] = copyEvent(event)
	}
	observation := Observation{Events: events, Snapshots: copies, Coordinated: coordinated, At: r.now().Sub(r.started), Boundary: uint64(len(events))}
	if err != nil {
		observation.Unavailable = err.Error()
	}
	return observation
}

func copyEvent(event Event) Event {
	event.Predecessors = slices.Clone(event.Predecessors)
	event.Fields = maps.Clone(event.Fields)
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
