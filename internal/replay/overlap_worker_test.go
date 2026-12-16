//go:build sim

package replay

import (
	"context"
	"fmt"
	"slices"
	"testing"

	overlap "github.com/jalsol/everett/internal/replay/collectorscenario"
	"github.com/jalsol/everett/scenario"
)

func runOverlap(t *testing.T, input Scenario, emit func(frame)) terminal {
	t.Helper()
	ctx := t.Context()
	session, err := overlap.Begin(ctx, input.Overlap.Holds)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(context.WithoutCancel(ctx)); err != nil {
			t.Error(err)
		}
	}()

	emitted := 0
	record := func() {
		state := session.Observe()
		for _, event := range state.Events[emitted:] {
			emit(frame{Record: &Record{Observation: &Observation{Kind: "event", Event: &event}}})
		}
		emitted = len(state.Events)
	}
	boundary := func(id int, choices []string) {
		record()
		emit(frame{Record: &Record{Boundary: &Boundary{ID: id, Choices: choices}}})
	}
	for i, choice := range input.Decisions {
		enabled := session.Enabled()
		boundary(i+1, enabled)
		if !slices.Contains(enabled, choice.Action) {
			return terminal{Invalid: fmt.Sprintf("decision %d: action %q unavailable", i+1, choice.Action)}
		}
		emit(frame{Record: &Record{Chosen: &choice}})
		if err := session.Choose(ctx, choice.Action); err != nil {
			t.Fatal(err)
		}
	}
	if enabled := session.Enabled(); len(enabled) > 0 {
		boundary(len(input.Decisions)+1, enabled)
		return terminal{Frontier: true}
	}
	v := session.Probe(ctx)
	record()
	return terminal{Verdicts: []Verdict{{Name: v.Property, Exercised: v.TriggerSequence != 0, Passed: v.Status == scenario.Satisfied, Property: &v}}}
}
