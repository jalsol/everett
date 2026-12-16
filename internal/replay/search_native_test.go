//go:build !sim

package replay

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// modelRun stands in for the worker when testing host-only search behavior.
func modelRun(_ context.Context, input Scenario, seed int64) (Artifact, error) {
	a := Artifact{Identity: Identity{Seed: seed, FixtureDigest: input.fixtureDigest()}, Scenario: input}
	choices := []string{collectB, finishSync}
	emit := func(record Record) {
		record.Sequence = len(a.Expected.Records) + 1
		a.Expected.Records = append(a.Expected.Records, record)
	}
	emit(Record{Observation: &Observation{Kind: "queue", Records: []string{"A"}}})
	for i, d := range input.Decisions {
		emit(Record{Boundary: &Boundary{ID: i + 1, Choices: slices.Clone(choices)}})
		emit(Record{Chosen: &d})
		choices = slices.DeleteFunc(choices, func(choice string) bool { return choice == d.Action })
	}
	if len(choices) > 0 {
		emit(Record{Boundary: &Boundary{ID: len(input.Decisions) + 1, Choices: choices}})
		a.Expected.Frontier = true
	} else {
		emit(Record{Observation: &Observation{Kind: "final", Records: []string{"B"}}})
		a.Scenario.Frontier = false
		a.Expected.Verdicts = []Verdict{{Name: preservationCheck, Exercised: true, Passed: true}}
		a.Expected.Checksum = "checksum"
	}
	return a, nil
}

func searchOptions(runs int) SearchOptions {
	return SearchOptions{Input: Scenario{Version: artifactVersion, Overlap: &OverlapConfig{Holds: true}},
		SimulationSeed: 17, CampaignSeed: 9, Policy: Guided, Runs: runs, Depth: 2, WallTime: time.Second}
}

func TestSearchHistories(t *testing.T) {
	first, err := explore(t.Context(), modelRun, searchOptions(5))
	if err != nil {
		t.Fatal(err)
	}
	second, err := explore(t.Context(), modelRun, searchOptions(5))
	first.Elapsed, second.Elapsed = 0, 0
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("same work budget produced different results: %v", err)
	}
	if !first.Exhaustive || len(first.Histories) != 5 {
		t.Fatalf("unexpected campaign: %+v", first)
	}
	complete := slices.DeleteFunc(slices.Clone(first.Histories), func(history History) bool {
		return history.Artifact.Expected.Frontier
	})
	left, right := complete[0], complete[1]
	if left.Parent == right.Parent || left.ID == right.ID ||
		!slices.Equal(left.Artifact.Expected.Records[len(left.Artifact.Expected.Records)-1].Observation.Records,
			right.Artifact.Expected.Records[len(right.Artifact.Expected.Records)-1].Observation.Records) {
		t.Fatalf("lost two histories that reach the same observed state: %v and %v", left.ID, right.ID)
	}
}

func TestSearchRejectsFalseSibling(t *testing.T) {
	drift := func(ctx context.Context, input Scenario, seed int64) (Artifact, error) {
		a, err := modelRun(ctx, input, seed)
		if len(input.Decisions) == 1 && input.Decisions[0].Action == collectB {
			a.Expected.Records[0].Observation.Records = nil
		}
		return a, err
	}
	report, err := explore(t.Context(), drift, searchOptions(5))
	if err != nil || report.Exhaustive || len(report.Histories) != 4 ||
		!slices.ContainsFunc(report.Histories, func(h History) bool {
			return h.ID == "root/"+collectB && strings.Contains(h.Rejection, "record 1")
		}) {
		t.Fatalf("false sibling accepted or discarded without evidence: %+v, %v", report, err)
	}
}

func TestSearchLimits(t *testing.T) {
	for _, testcase := range []struct {
		stop                   string
		runs, depth, remaining int
	}{
		{"run-limit", 2, 2, 2},
		{"depth-limit", 10, 1, 2},
	} {
		options := searchOptions(testcase.runs)
		options.Depth = testcase.depth
		report, err := explore(t.Context(), modelRun, options)
		if err != nil || report.Stop != testcase.stop || report.Exhaustive || len(report.Remaining) != testcase.remaining {
			t.Fatalf("%s: %+v, %v", testcase.stop, report, err)
		}
	}
	options := searchOptions(10)
	options.WallTime = 5 * time.Millisecond
	blocked := func(ctx context.Context, _ Scenario, _ int64) (Artifact, error) {
		<-ctx.Done()
		return Artifact{}, ctx.Err()
	}
	report, err := explore(t.Context(), blocked, options)
	if err != nil || report.Stop != "wall-time-limit" || report.Exhaustive || len(report.Remaining) != 1 ||
		report.Runs != 1 || report.Elapsed < options.WallTime {
		t.Fatalf("wall-time limit: %+v, %v", report, err)
	}
}
