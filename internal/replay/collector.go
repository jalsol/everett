package replay

type collector struct {
	pending []string
}

func (c *collector) acknowledge(batch []string) {
	// Model the bug: the acknowledgment also clears records outside the batch.
	if len(batch) != 0 {
		c.pending = nil
	}
}

const collectorOrderEnv = "EVERETT_COLLECTOR_ORDER"
const preservationCheck = "preserve-unacknowledged-record"
const (
	commitFirst = "commit-first"
	ackFirst    = "ack-first"
)

func runCollector(order string) (initial, final string, preserved bool) {
	c := collector{pending: []string{"A"}}
	batch := append([]string(nil), c.pending...)
	initial = c.pending[0]
	commit, committed := make(chan struct{}), make(chan struct{})
	go func() {
		<-commit
		c.pending = append(c.pending, "B")
		close(committed)
	}()

	if order == commitFirst {
		close(commit)
		<-committed
		c.acknowledge(batch)
	} else {
		c.acknowledge(batch)
		close(commit)
		<-committed
	}

	for _, record := range c.pending {
		final += record
		preserved = preserved || record == "B"
	}
	return initial, final, preserved
}
