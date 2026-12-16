//go:build !sim

package replay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	overlap "github.com/jalsol/everett/internal/replay/collectorscenario"
)

type Request struct {
	Command           string
	Mode              string
	Artifact          string
	Output            string
	Search            SearchOptions
	ReductionAttempts int
	Program           *ProgramRequest
}

type FindingReport struct {
	Signature  ViolationSignature `json:"signature"`
	Confirmed  bool               `json:"confirmed"`
	Evidence   string             `json:"evidence"`
	Artifact   string             `json:"artifact,omitempty"`
	Replay     []string           `json:"replay,omitempty"`
	Diagnostic string             `json:"diagnostic,omitempty"`
}

type HistoryReport struct {
	ID           string                `json:"id"`
	Parent       string                `json:"parent,omitempty"`
	Prefix       string                `json:"verified_prefix,omitempty"`
	Decisions    []Decision            `json:"decisions"`
	Frontier     bool                  `json:"frontier,omitempty"`
	Rejection    string                `json:"rejection,omitempty"`
	Verdicts     []Verdict             `json:"verdicts,omitempty"`
	PeerEvidence *overlap.PeerEvidence `json:"peer_evidence,omitempty"`
}

type CampaignReport struct {
	Project        *ProjectTest    `json:"project_test,omitempty"`
	Policy         Policy          `json:"policy"`
	CampaignSeed   uint64          `json:"campaign_seed"`
	SimulationSeed int64           `json:"simulation_seed"`
	Runs           int             `json:"runs"`
	ElapsedNS      int64           `json:"elapsed_ns"`
	Exhaustive     bool            `json:"exhaustive"`
	Stop           string          `json:"stop"`
	Remaining      []Candidate     `json:"remaining"`
	Histories      []HistoryReport `json:"histories"`
	Coverage       Coverage        `json:"coverage"`
}

type Summary struct {
	Version      int                    `json:"version"`
	Command      string                 `json:"command"`
	Mode         string                 `json:"mode,omitempty"`
	Result       string                 `json:"result"`
	ExitCode     int                    `json:"exit_code"`
	Error        string                 `json:"error,omitempty"`
	Campaign     *CampaignReport        `json:"campaign,omitempty"`
	PeerEvidence *overlap.PeerEvidence  `json:"peer_evidence,omitempty"`
	Artifact     *Artifact              `json:"artifact,omitempty"`
	Findings     []FindingReport        `json:"findings,omitempty"`
	Verdicts     []Verdict              `json:"verdicts,omitempty"`
	Required     []string               `json:"required,omitempty"`
	Program      *ProgramCampaignReport `json:"program,omitempty"`
}

func NewSummary(command string, code int, reason string) Summary {
	name := map[int]string{0: "satisfied", 1: "violation", 2: "incomplete"}[code]
	return Summary{Version: 1, Command: command, Result: name, ExitCode: code, Error: reason}
}

func readArtifact(path string) (Artifact, error) {
	file, err := os.Open(path)
	if err != nil {
		return Artifact{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxArtifactBytes+1))
	if err != nil {
		return Artifact{}, err
	}
	return decodeArtifact(data)
}

// Inspect parses an artifact without invoking a worker or requiring a checkout.
func Inspect(path string) Summary {
	artifact, err := readArtifact(path)
	if err != nil {
		return NewSummary("inspect", 2, err.Error())
	}
	summary := NewSummary("inspect", 0, "")
	summary.Result = "inspected"
	summary.Artifact = &artifact
	summary.PeerEvidence = overlapEvidence(artifact)
	return summary
}

func executeRequest(ctx context.Context, request Request, run historyRunner) Summary {
	if request.Command == "explore" {
		return executeSearch(ctx, request, run)
	}
	invalid := func(err error) Summary {
		summary := NewSummary("replay", 2, err.Error())
		summary.Mode = request.Mode
		return summary
	}
	if request.Command != "replay" || (request.Mode != "exact" && request.Mode != "regression") {
		return invalid(errors.New("replay requires exact or regression mode"))
	}
	previous, err := readArtifact(request.Artifact)
	if err != nil {
		return invalid(err)
	}
	if previous.Scenario.Frontier || previous.Expected.Frontier || previous.Expected.Invalid != "" {
		return invalid(errors.New("saved history is incomplete or invalid"))
	}
	current, err := run(ctx, previous.Scenario, previous.Identity.Seed)
	if err != nil {
		return invalid(err)
	}
	verdicts := current.Expected.Verdicts
	switch request.Mode {
	case "exact":
		err = verifyExact(previous, current)
	case "regression":
		verdicts, err = verifyRegression(previous, current)
	}
	if err != nil {
		return invalid(err)
	}
	required := previous.Expected.Verdicts
	var names []string
	for _, v := range required {
		names = append(names, v.Name)
	}
	code, reason := verdictResult(verdicts, names)
	summary := NewSummary("replay", code, reason)
	summary.Mode, summary.Verdicts, summary.Artifact, summary.Required = request.Mode, verdicts, &current, names
	summary.PeerEvidence = overlapEvidence(current)
	return summary
}

func verdictResult(values []Verdict, required []string) (int, string) {
	exercised := make(map[string]bool)
	for _, verdict := range values {
		if !verdict.Exercised {
			continue
		}
		if verdict.Property != nil && verdict.Property.Status != "violation" && verdict.Property.Status != "satisfied" {
			continue
		}
		if !verdict.Passed {
			return 1, ""
		}
		exercised[verdict.Name] = true
	}
	for _, name := range required {
		if !exercised[name] {
			return 2, fmt.Sprintf("required check %q lacked a satisfied, exercised verdict", name)
		}
	}
	if len(required) == 0 || len(values) == 0 {
		return 2, "missing required property evidence"
	}
	return 0, ""
}

func scenarioProperty(input Scenario) string {
	if input.Project != nil {
		return input.Project.Name
	}
	return preservationCheck
}

func executeSearch(ctx context.Context, request Request, run historyRunner) Summary {
	campaign, err := explore(ctx, run, request.Search)
	if err != nil {
		return NewSummary("explore", 2, err.Error())
	}
	required := []string{scenarioProperty(request.Search.Input)}
	var all []Verdict
	histories := make([]HistoryReport, 0, len(campaign.Histories))
	var findings []FindingReport
	incomplete := !campaign.Exhaustive
	confirmed := false
	directory := ""
	verifyCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for _, history := range campaign.Histories {
		a := history.Artifact
		report := HistoryReport{ID: history.ID, Parent: history.Parent, Prefix: history.Prefix,
			Decisions: a.Scenario.Decisions, Frontier: a.Expected.Frontier, Rejection: history.Rejection,
			Verdicts: a.Expected.Verdicts}
		if !report.Frontier && report.Rejection == "" {
			report.PeerEvidence = overlapEvidence(a)
		}
		histories = append(histories, report)
		if history.Rejection != "" {
			continue
		}
		all = append(all, a.Expected.Verdicts...)
		for _, violation := range violations(a) {
			finding := confirmFinding(verifyCtx, run, a, violation)
			if directory == "" {
				directory, err = findingDirectory(request.Output)
				if err != nil {
					return NewSummary("explore", 2, err.Error())
				}
			}
			paths, err := saveFinding(verifyCtx, run, finding, request.ReductionAttempts, directory, len(findings)+1)
			if err != nil {
				return NewSummary("explore", 2, err.Error())
			}
			findings = append(findings, paths)
			confirmed = confirmed || finding.Confirmed
			incomplete = incomplete || !finding.Confirmed
		}
	}
	code, reason := verdictResult(all, required)
	switch {
	case confirmed:
		code, reason = 1, ""
	case incomplete || code == 1:
		code = 2
		reason = "campaign incomplete or candidate violation lacked exact confirmation"
	}
	summary := NewSummary("explore", code, reason)
	summary.Required, summary.Verdicts, summary.Findings = required, all, findings
	summary.Campaign = &CampaignReport{Project: request.Search.Input.Project, Policy: campaign.Policy,
		CampaignSeed: campaign.CampaignSeed, SimulationSeed: campaign.SimulationSeed,
		Runs: campaign.Runs, ElapsedNS: int64(campaign.Elapsed), Exhaustive: campaign.Exhaustive,
		Stop: campaign.Stop, Remaining: campaign.Remaining, Histories: histories, Coverage: campaign.Coverage}
	return summary
}

func findingDirectory(output string) (string, error) {
	if err := os.MkdirAll(output, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(output, "everett-")
}

func saveFinding(ctx context.Context, run historyRunner, f Finding, attempts int, directory string, number int) (FindingReport, error) {
	report := FindingReport{Signature: f.Signature, Confirmed: f.Confirmed, Diagnostic: f.Diagnostic}
	base := filepath.Join(directory, fmt.Sprintf("finding-%d", number))
	report.Evidence = base + "-evidence.json"
	var evidence any = f
	if f.Confirmed {
		reduced, err := reduceFinding(ctx, run, f, decisionSteps(f.Discovery.Scenario), attempts)
		if err != nil {
			return report, err
		}
		evidence = reduced
		// Store one independently rerun artifact for exact replay. The
		// evidence report also preserves the initial discovery and both reruns.
		artifact := reduced.Shortest.Replays[0]
		data, err := artifact.encode()
		if err != nil {
			return report, err
		}
		report.Artifact = base + ".json"
		if err := os.WriteFile(report.Artifact, data, 0o600); err != nil {
			return report, err
		}
		report.Replay = []string{"everett", "replay", "--mode", "exact", report.Artifact}
	}
	data, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		return report, err
	}
	return report, os.WriteFile(report.Evidence, data, 0o600)
}
