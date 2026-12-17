//go:build !sim

package replay

import (
	"context"
	"testing"
	"time"
)

func TestRepositoryBuildBudgetPreservesReadyWorkers(t *testing.T) {
	ready := &repoWorker{Package: "ready"}
	campaign := repoCampaign{
		ctx: context.Background(), report: &RepoCampaignReport{},
		workers: map[string]*repoWorker{"ready": ready}, deadline: time.Now().Add(time.Minute),
	}
	missing := &repoTargetState{target: RepoTarget{Package: "cold"}, status: "pending"}
	if _, ok := campaign.workerFor(missing); ok || missing.status != "unattempted" || campaign.canRun(missing) || len(campaign.report.Gaps) != 1 {
		t.Fatalf("unbuilt package was not reported: %+v", missing)
	}
	if got, ok := campaign.workerFor(&repoTargetState{target: RepoTarget{Package: "ready"}}); !ok || got != ready {
		t.Fatal("exhausted preparation prevented execution of a cached worker")
	}
}
