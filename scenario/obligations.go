package scenario

import (
	"slices"
	"sync"
)

// Obligations records durable commits outside the restartable device.
type Obligations struct {
	mu      sync.Mutex
	pending map[string]struct{}
}

func (o *Obligations) Commit(record string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.pending == nil {
		o.pending = make(map[string]struct{})
	}
	o.pending[record] = struct{}{}
}

func (o *Obligations) Pending() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	records := make([]string, 0, len(o.pending))
	for record := range o.pending {
		records = append(records, record)
	}
	slices.Sort(records)
	return records
}

func (o *Obligations) acknowledge(record string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.pending, record)
}

// Delivered removes the exact records confirmed by an independent peer.
func (o *Obligations) Delivered(records []string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, record := range records {
		delete(o.pending, record)
	}
}
