//go:build !sim

package replay

import (
	"context"
	"fmt"
	"path/filepath"
	"time"
)

type RepositoryRequest struct {
	ProgramRequest
	Pattern      string
	DiscoverOnly bool
	AutoRuns     bool
}

type RepoCampaignReport struct {
	Pattern      string       `json:"pattern"`
	DiscoverOnly bool         `json:"discover_only"`
	Budget       int          `json:"budget"`
	Runs         int          `json:"runs"`
	Targets      []TestReport `json:"targets"`
}

type TestReport struct {
	ProgramCampaignReport
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

func (s testSuite) worker(ctx context.Context, w *repoWorkspace, t ProjectTest) (*programWorker, error) {
	worker := &programWorker{Target: t, dependencies: w.dependencies}
	worker.PackageDir = filepath.Join(w.Root, s.dirs[t.Package])
	return worker, worker.resolve(ctx, t.Package, w.Root, w.Env)
}

type searchTurn struct {
	worker *programWorker
	step   func(context.Context)
	finish func()
}

func RunRepository(ctx context.Context, r RepositoryRequest) (Summary, error) {
	parent := ctx
	command := "discover"
	if !r.DiscoverOnly {
		command = "fuzz"
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
	}
	suite, err := discoverTests(ctx, r.Pattern, r.Project.Name)
	if err != nil {
		return Summary{}, err
	}
	r.Runs = r.effectiveRuns(len(suite.tests))
	report := &RepoCampaignReport{Pattern: r.Pattern, DiscoverOnly: r.DiscoverOnly, Budget: r.Runs}
	summary := NewSummary(command, 0, "")
	summary.Repository = report
	for _, t := range suite.tests {
		report.Targets = append(report.Targets, TestReport{ProgramCampaignReport: ProgramCampaignReport{Project: t}, Status: "discovered"})
	}
	if r.DiscoverOnly {
		return summary, nil
	}
	if len(suite.tests) == 0 {
		return NewSummary(command, 2, "No matching tests. Add a Go test or scenario workload, or check the selector."), nil
	}
	w, err := prepareRepoWorkspace(ctx, suite.module, r.Output)
	if err != nil {
		return Summary{}, err
	}
	defer w.close()
	if r.Auto != nil {
		if len(suite.tests) != 1 {
			return Summary{}, fmt.Errorf("automatic crash exploration requires a single named workload")
		}
		if err := w.instrument(ctx, suite.tests[0].Package, r.CrashDeps...); err != nil {
			return Summary{}, err
		}
	}
	turns := prepareTurns(ctx, suite, w, r, report)
	ctx, cancel := context.WithTimeout(parent, r.WallTime)
	defer cancel()

	// Run confirmations as soon as a violation appears so another test cannot
	// exhaust the wall budget before the evidence is checked.
	for report.Runs < r.Runs && ctx.Err() == nil {
		before := report.Runs
		for i, turn := range turns {
			if report.Runs >= r.Runs || ctx.Err() != nil {
				break
			}
			tr := &report.Targets[i]
			if turn.worker == nil || (tr.Status != "running" && tr.Status != "discovered") {
				continue
			}
			tr.Status = "running"
			started := time.Now()
			turn.step(ctx)
			tr.ElapsedNS += time.Since(started).Nanoseconds()
			report.Runs++
			h := tr.Histories[len(tr.Histories)-1]
			switch {
			case h.Error != "":
				tr.Status, tr.Reason = "incomplete", h.Error
			case h.Program.Skipped:
				tr.Status, tr.Reason = "skipped", "Go test skipped"
			case len(programViolations(*h.Program)) > 0:
				tr.Status, tr.Stop = "completed", "violation"
				findings, err := retainProgramFindings(ctx, turn.worker.run, tr.ProgramCampaignReport, r.Output)
				if err != nil {
					return Summary{}, err
				}
				for j := range findings {
					findings[j].Target = tr.Project.Package + "." + tr.Project.Name
				}
				summary.Findings = append(summary.Findings, findings...)
				if result := programCampaignSummary(&tr.ProgramCampaignReport, findings); result.ExitCode == 2 {
					tr.Status, tr.Reason = "incomplete", result.Error
				}
			}
		}
		if report.Runs == before {
			break
		}
	}
	return finishSuite(report, turns, summary.Findings, ctx.Err() != nil), nil
}

// effectiveRuns guarantees one turn per discovered test when the caller left
// the budget at its default.
func (r RepositoryRequest) effectiveRuns(tests int) int {
	if r.AutoRuns && tests > r.Runs {
		return tests
	}
	return r.Runs
}

// Build one worker per package. A package that cannot build consumes no
// search turns. Leave tests beyond the budget unattempted.
func prepareTurns(ctx context.Context, suite testSuite, w *repoWorkspace, r RepositoryRequest, report *RepoCampaignReport) []searchTurn {
	turns := make([]searchTurn, len(suite.tests))
	workers := map[string]*programWorker{}
	blocked := map[string]error{}
	ready := 0
	for i, t := range suite.tests {
		if ready >= r.Runs {
			break
		}
		_, ok := workers[t.Package]
		if !ok {
			workers[t.Package], blocked[t.Package] = suite.worker(ctx, w, t)
			if blocked[t.Package] == nil && r.FaultProfile != nil {
				blocked[t.Package] = r.FaultProfile.ValidateFeatures(workers[t.Package].Identity.Features)
			}
		}
		tr := &report.Targets[i]
		if err := blocked[t.Package]; err != nil {
			tr.Status, tr.Reason = "blocked", err.Error()
			continue
		}
		ready++
		worker := *workers[t.Package]
		worker.Target = t
		turn := &turns[i]
		turn.worker = &worker
		turn.step, turn.finish = newSearch(t, worker.Identity.Features, r.ProgramRequest, worker.run, &tr.ProgramCampaignReport)
	}

	return turns
}

func finishSuite(report *RepoCampaignReport, turns []searchTurn, findings []FindingReport, timedOut bool) Summary {
	stop := "run-limit"
	if timedOut {
		stop = "wall-time-limit"
	}
	code, reason := 0, ""
	completed := 0
	for i, turn := range turns {
		tr := &report.Targets[i]
		switch tr.Status {
		case "discovered":
			tr.Status, tr.Reason = "unattempted", stop
		case "running":
			if timedOut {
				tr.Status, tr.Reason, tr.Stop = "incomplete", stop, stop
			} else {
				tr.Status = "completed"
			}
		case "incomplete", "skipped":
			if tr.Stop == "" {
				tr.Stop = tr.Status
			}
		}
		if turn.finish != nil {
			turn.finish()
			if tr.Stop == "" {
				tr.Stop = stop
			}
			if tr.Status == "completed" && tr.Stop != "violation" {
				if code, reason := programVerdictResult(tr.Verdicts); code != 0 {
					tr.Status, tr.Reason = "incomplete", reason
				}
			}
		}
		if tr.Status == "completed" {
			completed++
		} else if tr.Status != "skipped" && code == 0 {
			code, reason = 2, tr.Reason
		}
	}
	if completed == 0 && code == 0 {
		code, reason = 2, "all tests skipped"
	}
	for _, finding := range findings {
		if finding.Confirmed {
			code, reason = 1, ""
			break
		}
	}
	result := NewSummary("fuzz", code, reason)
	result.Repository = report
	result.Findings = findings
	if len(turns) == 1 {
		result.Program = &report.Targets[0].ProgramCampaignReport
		result.Verdicts = result.Program.Verdicts
		result.Required = catalogFromVerdicts(result.Verdicts)
	}
	return result
}
