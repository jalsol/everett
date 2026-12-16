// Package collector runs the collector overlap campaign through the public
// product API and the peer's upload boundary.
package collector

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/jalsol/everett/scenario"
)

const (
	Collect      = "collect"
	Sync         = "sync"
	FollowUp     = "follow-up-sync"
	WindowOpened = "observation-opened"
	WindowClosed = "observation-closed"
	Accepted     = "record-accepted"
	Uploaded     = "peer-upload"
	Prepared     = "batch-prepared"
	Acknowledged = "peer-acknowledged"
	Completed    = "sync-completed"
	Guarantee    = "preserve-unacknowledged-record"
)

type collectorAPI interface {
	Collect(context.Context, string) error
	Sync(context.Context) error
}

func register(r *scenario.Runner, c collectorAPI, peer *controlledPeer) error {
	if err := r.Register(Collect, scenario.Action{
		Available: func(record string) bool { return record == "A" || record == "B" },
		Run: func(ctx context.Context, op *scenario.Operation, record string) error {
			if err := c.Collect(ctx, record); err != nil {
				return err
			}
			return op.EmitFields(Accepted, map[string]string{"record": record})
		},
	}); err != nil {
		return err
	}
	if err := r.Register(Sync, scenario.Action{Run: syncAction(c, peer, false)}); err != nil {
		return err
	}
	return r.Register(FollowUp, scenario.Action{Run: syncAction(c, peer, true)})
}

func syncAction(c collectorAPI, peer *controlledPeer, followUp bool) func(context.Context, *scenario.Operation, string) error {
	return func(ctx context.Context, op *scenario.Operation, _ string) error {
		*peer = controlledPeer{op: op, followUp: followUp}
		defer func() { *peer = controlledPeer{} }()
		if followUp {
			if err := op.Emit(WindowOpened); err != nil {
				return err
			}
		}
		if err := c.Sync(ctx); err != nil {
			return err
		}
		if followUp {
			return op.Emit(WindowClosed)
		}
		return op.Emit(Completed)
	}
}

// The harness runs one sync at a time. It binds the operation before calling
// Sync, which invokes Upload synchronously.
type controlledPeer struct {
	op       *scenario.Operation
	followUp bool
}

func (p *controlledPeer) Upload(ctx context.Context, records []string) error {
	if p.op == nil {
		return errors.New("upload outside a sync")
	}
	batch := slices.Clone(records)
	encoded, err := json.Marshal(batch)
	if err != nil {
		return err
	}
	fields := map[string]string{"records": string(encoded)}
	if err := p.op.EmitFields(Uploaded, fields); err != nil {
		return err
	}
	if !p.followUp {
		if err := p.op.Checkpoint(Prepared); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return p.op.EmitFields(Acknowledged, fields)
}
