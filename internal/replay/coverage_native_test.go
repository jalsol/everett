//go:build !sim

package replay

import (
	"testing"
	"time"

	overlap "github.com/jalsol/everett/examples/collector"
	"github.com/jalsol/everett/scenario"
)

func TestProjectionPreservesTransitionsWithoutIDs(t *testing.T) {
	state := func(id scenario.ID, held bool, record string) Projection {
		event := func(kind, name string) Record {
			return Record{Observation: &Observation{Kind: "event", Event: &scenario.Event{
				Kind: kind, At: time.Hour, Occurrence: scenario.Occurrence{Operation: id, Name: name}, Held: held,
			}}}
		}
		return project(Artifact{Expected: Evidence{Records: []Record{
			event("start", overlap.Sync), event("milestone", overlap.Prepared),
			{Observation: &Observation{Kind: "queue", Records: []string{record}}},
		}}})
	}
	held := state(scenario.ID{Machine: "one", Epoch: 1, Number: 4}, true, "A")
	otherID := state(scenario.ID{Machine: "two", Epoch: 3, Number: 6}, true, "B")
	passive := state(scenario.ID{Machine: "one", Epoch: 1, Number: 4}, false, "A")
	if held != otherID || passive.Queue != held.Queue || passive.Concurrency == held.Concurrency {
		t.Fatalf("incorrect identity normalization or hold phase: %v %v %v", held, otherID, passive)
	}
	var index coverageIndex
	index.record(Projection{Queue: "2+"}, finishSync, held, nil)
	index.record(Projection{Queue: "0"}, collectB, otherID, nil)
	if got := index.totals(); got.Queue != (ProjectionTotals{States: 1, Transitions: 2}) {
		t.Fatalf("merged incoming queue transitions: %+v", got.Queue)
	}
}
