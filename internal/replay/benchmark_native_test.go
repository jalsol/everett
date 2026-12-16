//go:build !sim

package replay

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestPairedExplorationBenchmark(t *testing.T) {
	if testing.Short() {
		t.Skip("paired GoSim experiment")
	}
	driver := new(adapter)
	for _, budget := range []string{"fixed-run", "equal-time"} {
		for _, seed := range []uint64{7, 19, 43} {
			for _, policy := range []Policy{Uniform, Guided} {
				for _, faulty := range []bool{true, false} {
					// Process preparation is outside the paired time budget.
					driver.warm(t)
					options := searchOptions(4)
					options.CampaignSeed, options.SimulationSeed = seed, int64(seed)+101
					options.Policy, options.Input.Overlap.Faulty = policy, faulty
					options.WallTime = 5 * time.Second
					if budget == "equal-time" {
						options.Runs, options.WallTime = 10, time.Second
					}
					times := make(map[string]time.Duration)
					begin := time.Now()
					run := func(ctx context.Context, s Scenario, seed int64) (Artifact, error) {
						a, err := driver.runContext(ctx, t, s, seed)
						if err == nil {
							times[fmt.Sprint(a.Scenario.Decisions)] = time.Since(begin)
						}
						return a, err
					}
					campaign, err := explore(t.Context(), run, options)
					if err != nil {
						t.Fatal(err)
					}
					detected, replay := time.Duration(-1), time.Duration(0)
					defects := 0
					for _, history := range campaign.Histories {
						if history.Rejection != "" {
							t.Fatal(history.Rejection)
						}
						candidate := history.Artifact
						for _, violation := range violations(candidate) {
							detected = times[fmt.Sprint(candidate.Scenario.Decisions)]
							start := time.Now()
							finding := confirmFinding(t.Context(), run, candidate, violation)
							if !finding.Confirmed {
								t.Fatal(finding.Diagnostic)
							}
							replay += time.Since(start)
							defects++
						}
					}
					if detected < 0 {
						detected = -time.Millisecond
					}
					t.Logf("benchmark %s %d %s %t runs=%d detected_ms=%d defects=%d replay_ms=%d elapsed_ms=%d queue=%d/%d lifecycle=%d/%d concurrency=%d/%d remaining=%d",
						budget, seed, policy, faulty, campaign.Runs, detected/time.Millisecond, defects, replay/time.Millisecond,
						campaign.Elapsed/time.Millisecond, campaign.Coverage.Queue.States, campaign.Coverage.Queue.Transitions,
						campaign.Coverage.Lifecycle.States, campaign.Coverage.Lifecycle.Transitions,
						campaign.Coverage.Concurrency.States, campaign.Coverage.Concurrency.Transitions, len(campaign.Remaining))
				}
			}
		}
	}
}
