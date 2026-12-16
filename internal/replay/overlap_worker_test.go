//go:build sim

package replay

import (
	"fmt"
	"slices"
	"testing"

	"github.com/jalsol/everett/internal/overlap"
	"github.com/jalsol/everett/scenario"
)

func runOverlap(t *testing.T, input Scenario, emit func(frame)) terminal {
	t.Helper()
	f, err := overlap.New(input.Overlap.Faulty, input.Overlap.Holds)
	if err != nil {
		t.Fatal(err)
	}
	r := f.Runner
	ctx := t.Context()
	defer func() {
		if err := r.Teardown(ctx); err != nil {
			t.Error(err)
		}
	}()
	start := func(name, argument string) *scenario.Operation {
		op, err := r.Start(name, argument)
		if err != nil {
			t.Fatal(err)
		}
		return op
	}
	join := func(op *scenario.Operation) {
		if result, err := r.Join(ctx, op); err != nil || result.Err != nil {
			t.Fatalf("join: %+v, %v", result, err)
		}
	}
	emitted := 0
	record := func(kind string) scenario.Observation {
		state := r.Observe(f.Queue)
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
	join(start(overlap.Collect, "A"))
	op := start(overlap.Sync, "")
	batch, err := r.Await(ctx, op, overlap.Prepared, 1)
	if err != nil {
		t.Fatal(err)
	}

	enabled := []string{collectB, finishSync}
	boundary := func(id int) {
		record("queue")
		emit(frame{Record: &Record{Boundary: &Boundary{ID: id, Choices: slices.Clone(enabled)}}})
	}
	for i, choice := range input.Decisions {
		boundary(i + 1)
		if !slices.Contains(enabled, choice.Action) {
			return terminal{Invalid: fmt.Sprintf("decision %d: action %q unavailable", i+1, choice.Action)}
		}
		emit(frame{Record: &Record{Chosen: &choice}})
		switch choice.Action {
		case collectB:
			join(start(overlap.Collect, choice.Record))
		case finishSync:
			if batch.Held {
				if err := r.Release(op, batch.Occurrence); err != nil {
					t.Fatal(err)
				}
			}
			join(op)
		}
		enabled = slices.DeleteFunc(enabled, func(action string) bool { return action == choice.Action })
	}
	if len(enabled) > 0 {
		boundary(len(input.Decisions) + 1)
		return terminal{Frontier: true}
	}
	state := record("final")
	check := scenario.HistoricalCheck{Name: overlap.Guarantee, Trigger: overlap.Completed, Commit: overlap.Committed,
		Acknowledgment: overlap.Acknowledged, Records: scenario.View{Component: "queue", Name: "records"}}
	v := check.Evaluate(state)
	return terminal{Verdicts: []Verdict{{Name: v.Property, Exercised: v.TriggerSequence != 0, Passed: v.Status == scenario.Satisfied, Property: &v}}}
}
