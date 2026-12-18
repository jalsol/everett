//go:build !sim

package replay

import "testing"

func TestSuiteBudgetGaps(t *testing.T) {
	for _, tc := range []struct {
		name               string
		timeout, confirmed bool
		want               int
		reason             string
	}{
		{"run exhaustion", false, false, 2, "run-limit"},
		{"wall exhaustion", true, false, 2, "wall-time-limit"},
		{"confirmed takes precedence", true, true, 1, "wall-time-limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := &RepoCampaignReport{Targets: []TestReport{{Status: "running"}, {Status: "discovered"}, {Status: "blocked", Reason: "build failed"}}}
			var findings []FindingReport
			if tc.confirmed {
				findings = []FindingReport{{Confirmed: true}}
			}
			result := finishSuite(report, make([]searchTurn, 3), findings, tc.timeout)
			if result.ExitCode != tc.want || report.Targets[1].Status != "unattempted" || report.Targets[1].Reason != tc.reason || report.Targets[2].Reason != "build failed" {
				t.Fatalf("%+v: %+v", result, report.Targets)
			}
			if tc.timeout && report.Targets[0].Status != "incomplete" {
				t.Fatal("timed out target marked complete")
			}
		})
	}
}

func TestRepositoryDefaultBudgetCoversTests(t *testing.T) {
	for _, tc := range []struct {
		name     string
		request  RepositoryRequest
		tests    int
		wantRuns int
	}{
		{"default covers every test", RepositoryRequest{ProgramRequest: ProgramRequest{Runs: 100}, AutoRuns: true}, 150, 150},
		{"default keeps its floor", RepositoryRequest{ProgramRequest: ProgramRequest{Runs: 100}, AutoRuns: true}, 29, 100},
		{"explicit budget is honored", RepositoryRequest{ProgramRequest: ProgramRequest{Runs: 20}}, 29, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.request.effectiveRuns(tc.tests); got != tc.wantRuns {
				t.Fatalf("effectiveRuns = %d, want %d", got, tc.wantRuns)
			}
		})
	}
}
