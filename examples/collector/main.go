// Run from the checkout root with go run ./examples/collector.
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/jalsol/everett/examples/collector/product"
)

type demoPeer struct {
	collector          *product.Collector
	collectBeforeReply bool
	firstBatchReceived bool
	followUp           []string
}

func (p *demoPeer) Upload(ctx context.Context, batch []string) error {
	if p.firstBatchReceived {
		p.followUp = batch
		return nil
	}
	p.firstBatchReceived = true

	// Returning nil acknowledges the batch. Collecting B here puts it
	// in the queue while the first sync is still waiting for that reply.
	if p.collectBeforeReply {
		return p.collector.Collect(ctx, "B")
	}
	return nil
}

func followUp(collectBeforeReply bool) ([]string, error) {
	ctx := context.Background()
	peer := &demoPeer{collectBeforeReply: collectBeforeReply}
	collector := product.New(peer)
	peer.collector = collector

	if err := collector.Collect(ctx, "A"); err != nil {
		return nil, err
	}
	if err := collector.Sync(ctx); err != nil {
		return nil, err
	}
	if !collectBeforeReply {
		if err := collector.Collect(ctx, "B"); err != nil {
			return nil, err
		}
	}
	if err := collector.Sync(ctx); err != nil {
		return nil, err
	}
	return peer.followUp, nil
}

func main() {
	overlap, err := followUp(true)
	if err != nil {
		log.Fatal(err)
	}
	after, err := followUp(false)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("B collected before the first reply. Follow-up sent", overlap)
	fmt.Println("B collected after the first sync.   Follow-up sent", after)
}
