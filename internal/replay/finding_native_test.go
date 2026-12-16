//go:build !sim

package replay

import (
	"context"
	"strings"
	"testing"

	"github.com/jalsol/everett/scenario"
)

func findingExample() Artifact {
	a, _ := modelRun(context.Background(), overlapScenario(true, true, collectB), 1)
	a.Expected.Verdicts = []Verdict{{Name: preservationCheck, Exercised: true,
		Property: &scenario.Verdict{Property: preservationCheck, Trigger: "sync-completed", Status: scenario.Violation, Affected: []string{"B"}}}}
	return a
}

func TestFindingsRequireTwoExactReruns(t *testing.T) {
	discovery := findingExample()
	key := violations(discovery)[0]
	for _, drift := range []bool{false, true} {
		calls := 0
		run := func(context.Context, Scenario, int64) (Artifact, error) {
			calls++
			a := findingExample()
			if drift && calls == 2 {
				a.Expected.Checksum += "-different"
			}
			return a, nil
		}
		finding := confirmFinding(t.Context(), run, discovery, key)
		if calls != 2 || len(finding.Replays) != 2 || finding.Confirmed == drift {
			t.Fatalf("confirmation discarded evidence: %+v", finding)
		}
		if drift && !strings.Contains(finding.Diagnostic, "checksum changed") {
			t.Fatalf("divergent replay was not diagnosed: %+v", finding)
		}
	}
}

func TestFindingRejectsSemanticDrift(t *testing.T) {
	discovery := findingExample()
	run := func(context.Context, Scenario, int64) (Artifact, error) {
		a := findingExample()
		a.Expected.Records[0].Observation.Records = []string{"changed"}
		return a, nil
	}
	finding := confirmFinding(t.Context(), run, discovery, violations(discovery)[0])
	if finding.Confirmed || !strings.Contains(finding.Diagnostic, "record 1") || len(finding.Replays) != 1 {
		t.Fatalf("semantic drift was not retained: %+v", finding)
	}
}
