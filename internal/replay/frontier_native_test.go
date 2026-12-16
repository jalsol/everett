//go:build !sim

package replay

import (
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
