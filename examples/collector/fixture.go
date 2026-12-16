// Package collector contains the synthetic collector and peer used by Everett's experiments.
package collector

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/jalsol/everett/scenario"
)

const (
	Collect      = "collect"
	Sync         = "sync"
	Prepared     = "batch-prepared"
	Committed    = "durable-commit"
	Acknowledged = "peer-acknowledged"
	Completed    = "sync-completed"
	Guarantee    = "preserve-unacknowledged-record"
)

type Fixture struct {
	Runner   *scenario.Runner
	faulty   bool
	mu       sync.Mutex
	queue    []string
	revision uint64
	peer     peer
	ledger   scenario.Obligations
}

type peer struct {
	mu      sync.Mutex
	batches map[string][]string
}

func (p *peer) prepare(id string, records []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.batches == nil {
		p.batches = make(map[string][]string)
	}
	p.batches[id] = slices.Clone(records)
}

func (p *peer) acknowledge(id string) ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	batch, found := p.batches[id]
	if !found {
		return nil, fmt.Errorf("unknown or acknowledged batch %q", id)
	}
	delete(p.batches, id)
	return batch, nil
}

func New(faulty, holds bool) (*Fixture, error) {
	f := &Fixture{Runner: scenario.New("collector"), faulty: faulty}
	f.Runner.EnableHolds(holds)
	if err := f.Runner.Register(Collect, scenario.Action{Available: func(record string) bool {
		return record == "A" || record == "B"
	}, Run: f.collect}); err != nil {
		return nil, err
	}
	if err := f.Runner.Register(Sync, scenario.Action{Run: f.sync}); err != nil {
		return nil, err
	}
	return f, nil
}

func (f *Fixture) collect(_ context.Context, op *scenario.Operation, record string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queue = append(f.queue, record)
	f.revision++
	f.ledger.Commit(record)
	return op.EmitFields(Committed, map[string]string{"record": record})
}

func (f *Fixture) sync(_ context.Context, op *scenario.Operation, _ string) error {
	f.mu.Lock()
	batch := slices.Clone(f.queue)
	f.mu.Unlock()

	id := fmt.Sprintf("%d/%d", op.ID().Epoch, op.ID().Number)
	f.peer.prepare(id, batch)
	if err := op.Checkpoint(Prepared); err != nil {
		return err
	}
	accepted, err := f.peer.acknowledge(id)
	if err != nil {
		return err
	}
	f.ledger.Delivered(accepted)
	for _, record := range accepted {
		if err := op.EmitFields(Acknowledged, map[string]string{"batch": id, "record": record}); err != nil {
			return err
		}
	}

	f.mu.Lock()
	if f.faulty {
		f.queue = nil
	} else {
		f.queue = slices.DeleteFunc(f.queue, func(record string) bool { return slices.Contains(accepted, record) })
	}
	f.revision++
	f.mu.Unlock()
	return op.Emit(Completed)
}

func (f *Fixture) Queue() (scenario.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return scenario.Snapshot{Component: "queue", View: "records", Revision: f.revision,
		Records: slices.Clone(f.queue), Values: map[string]int64{"depth": int64(len(f.queue))}}, nil
}

func (f *Fixture) Pending() []string { return f.ledger.Pending() }
