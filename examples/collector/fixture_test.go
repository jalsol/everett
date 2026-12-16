package collector

import (
	"context"
	"slices"
	"testing"

	"github.com/jalsol/everett/scenario"
)

func TestPeerAcknowledgesOnlyNamedBatch(t *testing.T) {
	var p peer
	p.prepare("a", []string{"A"})
	p.prepare("b", []string{"B"})
	for _, test := range []struct {
		id   string
		want []string
	}{
		{"unknown", nil}, {"a", []string{"A"}}, {"a", nil}, {"b", []string{"B"}}, {"b", nil},
	} {
		records, err := p.acknowledge(test.id)
		if (err != nil) != (test.want == nil) || !slices.Equal(records, test.want) {
			t.Fatalf("acknowledge %s: %v, %v; want %v", test.id, records, err, test.want)
		}
	}
}

func TestCommitWhileBatchHeld(t *testing.T) {
	f, err := New(false, true)
	if err != nil {
		t.Fatal(err)
	}
	r := f.Runner
	defer r.Teardown(t.Context())
	start := func(name, arg string) *scenario.Operation {
		t.Helper()
		op, err := r.Start(name, arg)
		if err != nil {
			t.Fatal(err)
		}
		return op
	}
	join := func(op *scenario.Operation) {
		t.Helper()
		if result, err := r.Join(t.Context(), op); err != nil || result.Err != nil {
			t.Fatalf("join: %+v, %v", result, err)
		}
	}
	join(start(Collect, "A"))
	op := start(Sync, "")
	held, err := r.Await(context.Background(), op, Prepared, 1)
	if err != nil || !held.Held {
		t.Fatalf("prepare: %+v, %v", held, err)
	}
	join(start(Collect, "B"))
	if !slices.Equal(f.Pending(), []string{"A", "B"}) {
		t.Fatalf("before acknowledgment: %v", f.Pending())
	}
	if err := r.Release(op, held.Occurrence); err != nil {
		t.Fatal(err)
	}
	join(op)
	view, err := f.Queue()
	if err != nil || !slices.Equal(f.Pending(), []string{"B"}) || !slices.Equal(view.Records, []string{"B"}) {
		t.Fatalf("ledger %v, queue %v, error %v", f.Pending(), view.Records, err)
	}
}
