//go:build !sim

package replay

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	overlap "github.com/jalsol/everett/examples/collector"
	"github.com/jalsol/everett/scenario"
)

func TestOverlapOrderings(t *testing.T) {
	driver := new(adapter)
	losses := 0
	for _, faulty := range []bool{false, true} {
		for _, first := range []string{finishSync, collectB} {
			a, err := driver.run(t, overlapScenario(faulty, true, first), 1)
			if err != nil {
				t.Fatal(err)
			}
			records := a.Expected.Records
			preserved := slices.Contains(records[len(records)-1].Observation.Records, "B")
			verdict := a.Expected.Verdicts[0]
			if !preserved {
				losses++
				if verdict.Name != overlap.Guarantee || verdict.Property == nil || verdict.Property.Status != scenario.Violation ||
					!strings.Contains(verdict.Property.Detail, "[B]") || verdict.Property.TriggerSequence == 0 {
					t.Fatalf("failure artifact lacks preservation evidence: %+v", verdict.Property)
				}
			}
			if preserved == (faulty && first == collectB) || !verdict.Exercised || verdict.Passed != preserved {
				t.Fatalf("faulty=%v first=%s preserved=%v verdict=%+v", faulty, first, preserved, verdict.Property)
			}
			if directory := os.Getenv("EVERETT_CORPUS_EXPORT"); directory != "" && first == collectB {
				name := "overlap-clean.json"
				if faulty {
					name = "overlap-faulty.json"
				}
				repeated, err := driver.run(t, a.Scenario, a.Identity.Seed)
				if err != nil {
					t.Fatal(err)
				}
				if err := verifyExact(a, repeated); err != nil {
					t.Fatal(err)
				}
				data, err := a.encode()
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(directory, name), append(data, '\n'), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if losses != 1 {
		t.Fatalf("record B lost in %d combinations", losses)
	}
}

func TestControlledOverlapReplays(t *testing.T) {
	first, second := new(adapter), new(adapter)
	run := func(driver *adapter, input Scenario) Artifact {
		t.Helper()
		result, err := driver.run(t, input, 1)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	controlled := run(first, overlapScenario(true, true, collectB))
	data, err := controlled.encode()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := decodeArtifact(data)
	if err != nil {
		t.Fatal(err)
	}
	repeated := run(second, saved.Scenario)
	if err := verifyExact(saved, repeated); err != nil {
		t.Fatal(err)
	}
	if saved.Expected.Verdicts[0].Property.Status != scenario.Violation {
		t.Fatal("preservation failure was not exercised")
	}
	// Retain an explicit link from the release to preparation and the final trace.
	var held uint64
	released := false
	for _, record := range saved.Expected.Records {
		if record.Observation == nil || record.Observation.Event == nil {
			continue
		}
		event := record.Observation.Event
		if event.Occurrence.Name == overlap.Prepared && event.Held {
			held = event.Sequence
		}
		if event.Kind == "release" && held != 0 && slices.Contains(event.Predecessors, held) {
			released = true
		}
	}
	if !released || saved.Expected.Records[len(saved.Expected.Records)-1].Observation.Kind != "final" {
		t.Fatal("controlled artifact lost checkpoint causality or final evidence")
	}
	passive := run(second, overlapScenario(true, false, collectB))
	for _, record := range passive.Expected.Records {
		if record.Observation != nil && record.Observation.Event != nil && record.Observation.Event.Held {
			t.Fatal("passive rerun emitted a held checkpoint")
		}
	}
	t.Logf("overlap: controlled=%s passive=%s, retained_records=%d checksum=%s",
		saved.Expected.Verdicts[0].Property.Status, passive.Expected.Verdicts[0].Property.Status,
		len(saved.Expected.Records), saved.Expected.Checksum)
}
