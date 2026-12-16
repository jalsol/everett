package scenario

import (
	"context"
	"fmt"
	"testing"
)

// runWorkloadLocal is the ordinary go test handler: one run, failures as test errors.
func runWorkloadLocal(t *testing.T, ctx context.Context, workload Workload) {
	t.Helper()
	run, err := newWorkloadRun(workload, true, t)
	if err != nil {
		t.Fatal(err)
	}
	workloadContext := &WorkloadContext{run: run}
	err = workload.Run(ctx, workloadContext)
	if err := run.invalidErr(); err != nil {
		t.Fatal(err)
	}
	for _, failure := range run.finish() {
		t.Error(failure)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(run.failures) != 0 {
		t.Log(fmt.Sprintf("workload recorded %d assertion failure(s)", len(run.failures)))
	}
}
