//go:build !sim

package replay

import (
	"context"
	"testing"
	"time"

	overlap "github.com/jalsol/everett/examples/collector"
	"github.com/jalsol/everett/scenario"
)

func TestDiscoverBothCollectorOrders(t *testing.T) {
	driver := new(adapter)
	driver.warm(t)
	run := func(ctx context.Context, s Scenario, seed int64) (Artifact, error) {
		return driver.runContext(ctx, t, s, seed)
	}
	for _, faulty := range []bool{false, true} {
		options := searchOptions(5)
		options.Input.Overlap.Faulty = faulty
		options.WallTime = 5 * time.Second
		report, err := explore(t.Context(), run, options)
		if err != nil || !report.Exhaustive || report.Runs != 5 {
			t.Fatalf("faulty=%v discovery stopped: %v, %+v", faulty, err, report)
		}
		complete := make(map[string]scenario.Status)
		for _, history := range report.Histories {
			if history.Artifact.Expected.Frontier {
				continue
			}
			a := history.Artifact
			if len(a.Expected.Verdicts) != 1 || a.Expected.Verdicts[0].Name != overlap.Guarantee ||
				a.Expected.Verdicts[0].Property == nil {
				t.Fatalf("missing guarantee in %s", history.ID)
			}
			complete[a.Scenario.Decisions[0].Action] = a.Expected.Verdicts[0].Property.Status
		}
		want := scenario.Satisfied
		if faulty {
			want = scenario.Violation
		}
		if len(complete) != 2 || complete[collectB] != want || complete[finishSync] != scenario.Satisfied {
			t.Fatalf("faulty=%v observed %v", faulty, complete)
		}
	}
}
