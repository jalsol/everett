package replay

const (
	preservationCheck = "preserve-unacknowledged-record"
	commitFirst       = "commit-first"
	ackFirst          = "ack-first"
)

type collector struct {
	pending []string
}

func (c *collector) acknowledge(batch []string) {
	// Model the bug: the acknowledgment also clears records outside the batch.
	if len(batch) != 0 {
		c.pending = nil
	}
}

func (c *collector) complete(batch []string, decision Decision, record func(string, []string)) {
	commit, committed := make(chan struct{}), make(chan struct{})
	go func() {
		<-commit
		c.pending = append(c.pending, decision.Record)
		close(committed)
	}()
	finishCommit := func() {
		close(commit)
		<-committed
		record("committed", c.pending)
	}
	finishAck := func() {
		c.acknowledge(batch)
		record("acknowledged", c.pending)
	}
	if decision.Action == commitFirst {
		finishCommit()
		finishAck()
	} else {
		finishAck()
		finishCommit()
	}
}
