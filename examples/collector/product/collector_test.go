package product_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jalsol/everett/examples/collector/product"
)

type peer struct {
	batches [][]string
	err     error
}

func (p *peer) Upload(_ context.Context, records []string) error {
	p.batches = append(p.batches, records)
	return p.err
}

func TestSyncUploadsAcceptedRecords(t *testing.T) {
	p := &peer{}
	c := product.New(p)

	if err := c.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, record := range []string{"A", "B"} {
		if err := c.Collect(t.Context(), record); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := c.Sync(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if want := [][]string{{"A", "B"}}; !reflect.DeepEqual(p.batches, want) {
		t.Fatalf("uploads = %v, want %v", p.batches, want)
	}
}

func TestSyncRetriesUnacknowledgedBatch(t *testing.T) {
	rejected := errors.New("peer rejected the batch")
	p := &peer{err: rejected}
	c := product.New(p)
	if err := c.Collect(t.Context(), "A"); err != nil {
		t.Fatal(err)
	}
	if err := c.Sync(t.Context()); !errors.Is(err, rejected) {
		t.Fatalf("sync = %v, want %v", err, rejected)
	}
	p.err = nil
	if err := c.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"A"}, {"A"}}; !reflect.DeepEqual(p.batches, want) {
		t.Fatalf("uploads = %v, want %v", p.batches, want)
	}
}
