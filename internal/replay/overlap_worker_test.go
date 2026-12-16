//go:build sim

package replay

import (
	"fmt"
	"slices"
	"testing"

	overlap "github.com/jalsol/everett/examples/collector"
	"github.com/jalsol/everett/scenario"
)

func runOverlap(t *testing.T, input Scenario, emit func(frame)) terminal {
	t.Helper()
	ctx := t.Context()
	trial, err := overlap.Begin(ctx, input.Overlap.Faulty, input.Overlap.Holds)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := trial.Close(ctx); err != nil {
			t.Error(err)
		}
	}()

	emitted := 0
	record := func(kind string) scenario.Observation {
		state := trial.Observe()
		for _, event := range state.Events[emitted:] {
			emit(frame{Record: &Record{Observation: &Observation{Kind: "event", Event: &event}}})
		}
		emitted = len(state.Events)
		if len(state.Snapshots) != 1 {
			t.Fatal("missing queue snapshot")
		}
		emit(frame{Record: &Record{Observation: &Observation{Kind: kind, Records: state.Snapshots[0].Records}}})
		return state
	}
	boundary := func(id int, choices []string) {
		record("queue")
		emit(frame{Record: &Record{Boundary: &Boundary{ID: id, Choices: choices}}})
	}
	for i, choice := range input.Decisions {
		enabled := trial.Enabled()
		boundary(i+1, enabled)
		if !slices.Contains(enabled, choice.Action) {
			return terminal{Invalid: fmt.Sprintf("decision %d: action %q unavailable", i+1, choice.Action)}
		}
		emit(frame{Record: &Record{Chosen: &choice}})
		if err := trial.Choose(ctx, choice.Action); err != nil {
			t.Fatal(err)
		}
	}
	if enabled := trial.Enabled(); len(enabled) > 0 {
		boundary(len(input.Decisions)+1, enabled)
		return terminal{Frontier: true}
	}
	v := overlap.CheckPreservation(record("final"))
	return terminal{Verdicts: []Verdict{{Name: v.Property, Exercised: v.TriggerSequence != 0, Passed: v.Status == scenario.Satisfied, Property: &v}}}
}
