//go:build !sim

package replay

import (
	"context"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestOverlapFrontier(t *testing.T) {
	driver := new(adapter)
	input := overlapScenario(true, true, collectB)
	input.Frontier, input.Decisions = true, nil
	run := func() Artifact {
		t.Helper()
		result, err := driver.run(t, input, 1)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first, repeated := run(), run()
	records := first.Expected.Records
	boundary := records[len(records)-1].Boundary
	if !first.Expected.Frontier || boundary == nil || !slices.Equal(boundary.Choices, []string{collectB, finishSync}) ||
		len(first.Expected.Verdicts) != 0 {
		t.Fatalf("frontier was not stopped before cleanup: %+v", first.Expected)
	}
	if _, err := verifyPrefix(first, repeated, 1); err != nil {
		t.Fatal(err)
	}
	input.Decisions = []Decision{{Action: collectB, Record: "B"}, {Action: collectB, Record: "B"}}
	broken := run()
	if !strings.Contains(broken.Expected.Invalid, "decision 2") {
		t.Fatalf("invalid continuation: %q", broken.Expected.Invalid)
	}
	chosen := 0
	for _, record := range broken.Expected.Records {
		if record.Chosen != nil {
			chosen++
		}
	}
	if chosen != 1 {
		t.Fatalf("unavailable action was executed or substituted: %v", broken.Expected.Records)
	}
}

func TestGeneratedSuffixReplaysWithoutPolicy(t *testing.T) {
	driver := new(adapter)
	run := func(_ context.Context, input Scenario, seed int64) (Artifact, error) {
		return driver.run(t, input, seed)
	}
	input := overlapScenario(true, true, collectB)
	input.Decisions = nil
	randomPolicy := func(r *rand.Rand, choices []string) string { return choices[r.IntN(len(choices))] }
	result, err := continueHistory(t.Context(), run, input, 17, 4, 2, randomPolicy)
	if err != nil || result.Expected.Frontier || result.Identity.Seed != 17 || len(result.Scenario.Decisions) != 2 {
		t.Fatalf("generated history: %+v, %v", result.Scenario, err)
	}
	changedPolicy := func(_ *rand.Rand, choices []string) string {
		for _, candidate := range choices {
			if candidate != result.Scenario.Decisions[0].Action {
				return candidate
			}
		}
		return choices[0]
	}
	different, err := continueHistory(t.Context(), run, input, 17, 4, 1, changedPolicy)
	if err != nil || !different.Expected.Frontier || different.Scenario.Decisions[0] == result.Scenario.Decisions[0] {
		t.Fatalf("changed policy did not select a different frontier: %+v, %v", different.Scenario, err)
	}
	repeated, err := run(t.Context(), result.Scenario, 17)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compareRecords(result.Expected.Records, repeated.Expected.Records); err != nil {
		t.Fatalf("replay did not consume the saved suffix: %v", err)
	}
}
