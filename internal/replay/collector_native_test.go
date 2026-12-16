//go:build !sim

package replay

import (
	"testing"

	"github.com/neria-cloud/gosim/metatesting"
)

func TestCollectorContinuations(t *testing.T) {
	worker := metatesting.ForPackage(t, metatesting.Options{})
	run := func(order string) map[string]any {
		t.Helper()
		result, err := worker.Run(t, &metatesting.RunConfig{
			Test: "TestCollectorWorker", Seed: 1,
			ExtraEnv: []string{collectorOrderEnv + "=" + order},
		})
		if err != nil {
			t.Fatal(err)
		}
		if result.Failed || result.Err != "" {
			t.Fatalf("worker failed: %s", result.Err)
		}
		for _, entry := range metatesting.ParseLog(result.LogOutput) {
			if entry["msg"] == "everett.collector" {
				return entry
			}
		}
		t.Fatal("missing collector observation")
		return nil
	}
	lost := run(commitFirst)
	saved := run(ackFirst)
	if lost["initial"] != "A" || saved["initial"] != lost["initial"] {
		t.Fatalf("initial observations differ: %v and %v", lost["initial"], saved["initial"])
	}
	if lost["final"] != "" || saved["final"] != "B" ||
		lost[preservationCheck] != false || saved[preservationCheck] != true {
		t.Fatalf("unexpected collector outcomes: %v and %v", lost, saved)
	}
}
