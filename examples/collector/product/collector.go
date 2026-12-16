// Package product implements an in-memory collector that uploads records to a peer.
package product

import (
	"context"
	"slices"
	"sync"
)

// Peer accepts a batch of records. A nil error acknowledges every record in
// the batch. The peer may retain the batch after Upload returns.
type Peer interface {
	Upload(ctx context.Context, records []string) error
}

type Collector struct {
	peer   Peer
	syncMu sync.Mutex
	mu     sync.Mutex
	queue  []string
}

func New(peer Peer) *Collector {
	return &Collector{peer: peer}
}

// Collect accepts a record into the in-memory queue on a successful return.
func (c *Collector) Collect(ctx context.Context, record string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	c.queue = append(c.queue, record)
	return nil
}

// Sync offers every record pending at the start of the sync. An empty queue
// succeeds without calling the peer. A nonempty sync requires acknowledgment.
func (c *Collector) Sync(ctx context.Context) error {
	c.syncMu.Lock()
	defer c.syncMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}

	// Copy the batch under the lock so Collect can run during Upload.
	c.mu.Lock()
	batch := slices.Clone(c.queue)
	c.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	if err := c.peer.Upload(ctx, batch); err != nil {
		return err
	}

	c.mu.Lock()
	c.queue = nil
	c.mu.Unlock()
	return nil
}
