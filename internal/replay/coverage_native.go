//go:build !sim

package replay

import (
	"fmt"

	overlap "github.com/jalsol/everett/internal/replay/collectorscenario"
	"github.com/jalsol/everett/scenario"
)

type Projection struct {
	Uploads     string
	Lifecycle   string
	Concurrency string
}

func overlapEvidence(a Artifact) *overlap.PeerEvidence {
	if a.Identity.Trace != overlapTrace {
		return nil
	}
	var trace scenario.Observation
	for _, record := range a.Expected.Records {
		if o := record.Observation; o != nil && o.Event != nil {
			trace.Events = append(trace.Events, *o.Event)
		}
	}
	trace.Boundary = uint64(len(trace.Events))
	_, peer := overlap.CheckPreservation(trace)
	return &peer
}

func project(a Artifact) Projection {
	type operation struct {
		name string
		held bool
	}
	active := make(map[scenario.ID]operation)
	lifecycle := "idle"
	for _, record := range a.Expected.Records {
		o := record.Observation
		if o == nil {
			continue
		}
		if o.Event != nil {
			event := o.Event
			id := event.Occurrence.Operation
			switch event.Kind {
			case "start":
				active[id] = operation{name: event.Occurrence.Name}
				if event.Occurrence.Name == overlap.Sync {
					lifecycle = "sync-active"
				}
				if event.Occurrence.Name == overlap.FollowUp {
					lifecycle = "follow-up-active"
				}
			case "milestone":
				if event.Occurrence.Name == overlap.Prepared {
					lifecycle = "batch-prepared"
				}
				if event.Held {
					state := active[id]
					state.held = true
					active[id] = state
				}
			case "release":
				state := active[id]
				state.held = false
				active[id] = state
			case "complete", "interrupt":
				switch active[id].name {
				case overlap.Sync:
					lifecycle = "sync-terminal"
				case overlap.FollowUp:
					lifecycle = "follow-up-terminal"
				}
				delete(active, id)
			case "restart":
				lifecycle = "restarted"
			}
		}
	}
	held := 0
	for _, op := range active {
		if op.held {
			held++
		}
	}
	uploads := "unknown"
	if peer := overlapEvidence(a); peer != nil {
		switch {
		case peer.FollowUpUploads != nil:
			uploads = bucket(len(peer.FollowUpUploads))
		case lifecycle != "follow-up-active" && lifecycle != "follow-up-terminal" && peer.FirstUploads != nil:
			uploads = bucket(len(peer.FirstUploads))
		}
	}
	return Projection{Uploads: uploads, Lifecycle: lifecycle,
		Concurrency: fmt.Sprintf("active=%s, held=%s", bucket(len(active)), bucket(held))}
}

func bucket(n int) string {
	switch n {
	case 0:
		return "0"
	case 1:
		return "1"
	default:
		return "2+"
	}
}

type transition struct{ From, Action, To string }

type projectionGraph struct {
	States map[string]int
	Edges  map[transition]int
}

type coverageIndex struct {
	Uploads, Lifecycle, Concurrency projectionGraph
	Triggers                        map[string]int
}

type ProjectionTotals struct {
	States      int `json:"states"`
	Transitions int `json:"transitions"`
}

type Coverage struct {
	Uploads     ProjectionTotals `json:"uploads"`
	Lifecycle   ProjectionTotals `json:"lifecycle"`
	Concurrency ProjectionTotals `json:"concurrency"`
	Triggers    map[string]int   `json:"triggers,omitempty"`
}

func (g *projectionGraph) record(from, action, to string) {
	if g.States == nil {
		g.States, g.Edges = make(map[string]int), make(map[transition]int)
	}
	g.States[to]++
	if action != "" {
		g.Edges[transition{from, action, to}]++
	}
}

func (c *coverageIndex) record(from Projection, action string, to Projection, verdicts []Verdict) {
	c.Uploads.record(from.Uploads, action, to.Uploads)
	c.Lifecycle.record(from.Lifecycle, action, to.Lifecycle)
	c.Concurrency.record(from.Concurrency, action, to.Concurrency)
	for _, verdict := range verdicts {
		if verdict.Exercised {
			if c.Triggers == nil {
				c.Triggers = make(map[string]int)
			}
			c.Triggers[verdict.Name]++
		}
	}
}

func (c coverageIndex) totals() Coverage {
	totals := func(g projectionGraph) ProjectionTotals {
		return ProjectionTotals{States: len(g.States), Transitions: len(g.Edges)}
	}
	return Coverage{Uploads: totals(c.Uploads), Lifecycle: totals(c.Lifecycle),
		Concurrency: totals(c.Concurrency), Triggers: c.Triggers}
}
