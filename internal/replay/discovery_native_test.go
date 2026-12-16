//go:build !sim

package replay

import (
	"context"
	"testing"
	"time"

	overlap "github.com/jalsol/everett/internal/replay/collectorscenario"
	"github.com/jalsol/everett/scenario"
)

func TestDiscoverBothCollectorOrders(t *testing.T) {
	driver := new(adapter)
	driver.warm(t)
	run := func(ctx context.Context, s Scenario, seed int64) (Artifact, error) {
		return driver.runContext(ctx, t, s, seed)
	}
	options := searchOptions(5)
	options.WallTime = 5 * time.Second
	report, err := explore(t.Context(), run, options)
	if err != nil || !report.Exhaustive || report.Runs != 5 {
		t.Fatalf("discovery stopped: %v, %+v", err, report)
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
	if len(complete) != 2 || complete[collect] != scenario.Violation || complete[finishSync] != scenario.Satisfied {
		t.Fatalf("observed %v", complete)
	}
}
