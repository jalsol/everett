//go:build !sim

package replay

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestReduceVerifiedHistory(t *testing.T) {
	discovery := findingExample()
	discovery.Scenario.Decisions = []Decision{{Action: "start"}, {Action: "wait"}, {Action: "noise-a"}, {Action: "noise-b"}, {Action: "finish"}}
	original := Finding{Discovery: discovery, Confirmed: true, Signature: violations(discovery)[0]}
	steps := decisionSteps(discovery.Scenario)
	steps[1].Requires = []string{steps[0].ID}
	run := func(_ context.Context, s Scenario, _ int64) (Artifact, error) {
		has := func(action string) bool {
			return slices.ContainsFunc(s.Decisions, func(d Decision) bool { return d.Action == action })
		}
		a := findingExample()
		a.Scenario = s
		if has("wait") && !has("start") {
			t.Fatal("candidate dropped a prerequisite without its dependent")
		}
		if !has("finish") || (has("start") && !has("wait")) {
			return Artifact{}, errors.New("candidate cannot reach completion")
		}
		if !has("start") {
			a.Expected.Verdicts[0].Property.Affected = []string{"C"}
		}
		return a, nil
	}

	outcome, err := reduceFinding(t.Context(), run, original, steps, 16)
	if err != nil || len(outcome.Steps) != 3 || !outcome.Shortest.Confirmed ||
		len(outcome.Original.Discovery.Scenario.Decisions) != 5 || outcome.Steps[1].ID != steps[1].ID {
		t.Fatalf("reduction did not retain both verified histories: %+v, %v", outcome, err)
	}
	if outcome.Attempts[0].Result != "required violation absent or changed" ||
		!slices.Equal(outcome.Attempts[0].Removed, []string{steps[0].ID, steps[1].ID}) {
		t.Fatalf("missing different-violation evidence: %+v", outcome.Attempts[0])
	}
	short, err := reduceFinding(t.Context(), run, original, steps, 1)
	if err != nil || short.Stop != "attempt-limit" || len(short.Attempts) != 1 || len(short.Steps) != 5 {
		t.Fatalf("attempt limit did not keep original: %+v, %v", short, err)
	}

	steps[0].Requires = []string{"unknown"}
	if _, err := reduceFinding(t.Context(), run, original, steps, 1); err == nil {
		t.Fatal("invalid prerequisite was accepted")
	}
}
