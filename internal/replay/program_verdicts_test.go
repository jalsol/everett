//go:build !sim

package replay

import (
	"strings"
	"testing"

	"github.com/jalsol/everett/internal/testprotocol"
	"github.com/jalsol/everett/scenario"
)

func TestProgramAssertionKindsAcrossCampaign(t *testing.T) {
	catalog := []testprotocol.Property{
		{ID: "always", Kind: "always"},
		{ID: "always-or-unreachable", Kind: "always-or-unreachable"},
		{ID: "sometimes", Kind: "sometimes"},
		{ID: "reachable", Kind: "reachable"},
		{ID: "unreachable", Kind: "unreachable"},
	}
	histories := []ProgramHistory{{
		Evaluations: []testprotocol.Evaluation{
			{Property: "always", Kind: "always", Condition: false},
			{Property: "always-or-unreachable", Kind: "always-or-unreachable", Condition: true},
			{Property: "sometimes", Kind: "sometimes", Condition: true},
			{Property: "reachable", Kind: "reachable", Condition: false},
			{Property: "unreachable", Kind: "unreachable", Condition: false},
		},
	}, {
		Evaluations: []testprotocol.Evaluation{
			{Property: "always", Kind: "always", Condition: true},
			{Property: "always-or-unreachable", Kind: "always-or-unreachable", Condition: true},
			{Property: "sometimes", Kind: "sometimes", Condition: false},
			{Property: "reachable", Kind: "reachable", Condition: true},
			{Property: "unreachable", Kind: "unreachable", Condition: false},
		},
	}}
	verdicts := aggregateProgramVerdicts(catalog, histories, true)
	want := map[string]scenario.Status{
		"always": scenario.Violation, "always-or-unreachable": scenario.Satisfied,
		"sometimes": scenario.Satisfied, "reachable": scenario.Satisfied, "unreachable": scenario.Satisfied,
	}
	for _, verdict := range verdicts {
		if verdict.Property == nil || verdict.Property.Status != want[verdict.Name] {
			t.Fatalf("verdict for %s = %+v, want %s", verdict.Name, verdict, want[verdict.Name])
		}
	}
	if len(verdicts) != len(catalog) {
		t.Fatalf("campaign reported %d of %d declared properties", len(verdicts), len(catalog))
	}
}

func TestProgramAssertionKindsUnmetAndReached(t *testing.T) {
	catalog := []testprotocol.Property{
		{ID: "sometimes", Kind: "sometimes"},
		{ID: "unreachable", Kind: "unreachable"},
		{ID: "never-evaluated", Kind: "always"},
	}
	verdicts := aggregateProgramVerdicts(catalog, []ProgramHistory{{
		Evaluations: []testprotocol.Evaluation{
			{Property: "sometimes", Kind: "sometimes", Condition: false},
			{Property: "unreachable", Kind: "unreachable", Condition: true},
		},
	}}, false)
	byName := make(map[string]Verdict, len(verdicts))
	for _, verdict := range verdicts {
		byName[verdict.Name] = verdict
	}
	if byName["sometimes"].Property.Status != scenario.Unexercised || byName["sometimes"].Passed {
		t.Fatalf("unsatisfied Sometimes = %+v", byName["sometimes"])
	}
	if byName["unreachable"].Property.Status != scenario.Violation || byName["unreachable"].Passed {
		t.Fatalf("reached Unreachable = %+v", byName["unreachable"])
	}
	if byName["never-evaluated"].Property.Status != scenario.Unexercised || byName["never-evaluated"].Exercised {
		t.Fatalf("unevaluated property = %+v", byName["never-evaluated"])
	}
	if !strings.Contains(byName["sometimes"].Property.Detail, "0 of 1") {
		t.Fatalf("unmet Sometimes detail: %q", byName["sometimes"].Property.Detail)
	}
	if !strings.Contains(byName["unreachable"].Property.Detail, "reached") {
		t.Fatalf("reached Unreachable detail: %q", byName["unreachable"].Property.Detail)
	}
}

func TestProgramCatalogConflict(t *testing.T) {
	var catalog programCatalog
	first := []testprotocol.Property{{ID: "p", Kind: "always"}}
	if err := catalog.merge(first); err != nil {
		t.Fatal(err)
	}
	if err := catalog.merge(first); err != nil {
		t.Fatal(err)
	}
	if err := catalog.merge([]testprotocol.Property{{ID: "p", Kind: "sometimes"}}); err == nil {
		t.Fatal("conflicting property declaration was accepted")
	}
	if err := catalog.merge([]testprotocol.Property{{ID: "p", Kind: "always"}, {ID: "q", Kind: "always"}}); err == nil {
		t.Fatal("changed property catalog was accepted")
	}
}
