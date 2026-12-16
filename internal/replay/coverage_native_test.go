//go:build !sim

package replay

import (
	"testing"
	"time"

	overlap "github.com/jalsol/everett/internal/replay/collectorscenario"
	"github.com/jalsol/everett/scenario"
)

func TestProjectionPreservesTransitionsWithoutIDs(t *testing.T) {
	state := func(id scenario.ID, held bool, record string) Projection {
		artifact := Artifact{Identity: Identity{Trace: overlapTrace}}
		for _, event := range []scenario.Event{
			{Kind: "start", Occurrence: scenario.Occurrence{Operation: id, Name: overlap.Sync}},
			{Kind: "milestone", Occurrence: scenario.Occurrence{Operation: id, Name: overlap.Uploaded},
				Fields: map[string]string{"records": `["` + record + `"]`}},
			{Kind: "milestone", Occurrence: scenario.Occurrence{Operation: id, Name: overlap.Prepared}, Held: held},
		} {
			event.Sequence, event.At = uint64(len(artifact.Expected.Records)+1), time.Hour
			artifact.Expected.Records = append(artifact.Expected.Records, Record{Observation: &Observation{Kind: "event", Event: &event}})
		}
		return project(artifact)
	}
	held := state(scenario.ID{Machine: "one", Epoch: 1, Number: 4}, true, "A")
	otherID := state(scenario.ID{Machine: "two", Epoch: 3, Number: 6}, true, "B")
	passive := state(scenario.ID{Machine: "one", Epoch: 1, Number: 4}, false, "A")
	if held.Uploads != "1" || held != otherID || passive.Uploads != held.Uploads || passive.Concurrency == held.Concurrency {
		t.Fatalf("incorrect identity normalization or hold phase: %v %v %v", held, otherID, passive)
	}
	var index coverageIndex
	index.record(Projection{Uploads: "2+"}, finishSync, held, nil)
	index.record(Projection{Uploads: "0"}, collect, otherID, nil)
	if got := index.totals(); got.Uploads != (ProjectionTotals{States: 1, Transitions: 2}) {
		t.Fatalf("merged incoming upload transitions: %+v", got.Uploads)
	}
}

func TestProjectionDistinguishesUnknownAndEmptyUploads(t *testing.T) {
	probe := scenario.ID{Machine: "collector", Epoch: 1, Number: 4}
	artifact := Artifact{Identity: Identity{Trace: overlapTrace}}
	add := func(kind, name string) {
		event := scenario.Event{Kind: kind, Occurrence: scenario.Occurrence{Operation: probe, Name: name},
			Sequence: uint64(len(artifact.Expected.Records) + 1)}
		artifact.Expected.Records = append(artifact.Expected.Records, Record{Observation: &Observation{Kind: "event", Event: &event}})
	}
	add("milestone", overlap.Completed)
	add("start", overlap.FollowUp)
	add("milestone", overlap.WindowOpened)
	if got := project(artifact); got.Uploads != "unknown" || got.Lifecycle != "follow-up-active" {
		t.Fatalf("open window = %+v", got)
	}
	add("milestone", overlap.WindowClosed)
	add("complete", "")
	if got := project(artifact); got.Uploads != "unknown" {
		t.Fatalf("unjoined window = %+v", got)
	}
	add("join", "")
	if got := project(artifact); got.Uploads != "0" || got.Lifecycle != "follow-up-terminal" {
		t.Fatalf("closed empty window = %+v", got)
	}
}
