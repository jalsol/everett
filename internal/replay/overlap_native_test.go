//go:build !sim

package replay

import (
	"slices"
	"strings"
	"testing"

	"github.com/jalsol/everett/internal/overlap"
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
		}
	}
	if losses != 1 {
		t.Fatalf("record B lost in %d combinations", losses)
	}
}
