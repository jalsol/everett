//go:build !sim

package replay

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
)

type ProgramRequest struct {
	Project      ProjectTest
	CampaignSeed uint64
	Seeds        []int64
	Runs         int
	WallTime     time.Duration
	InputSeed    uint64
	Output       string
	Policy       Policy
	FaultProfile *testprotocol.FaultProfile
}

type ProgramHistory struct {
	Seed        int64                     `json:"seed"`
	InputSeed   uint64                    `json:"input_seed"`
	Decisions   []testprotocol.Decision   `json:"decisions,omitempty"`
	Properties  []testprotocol.Property   `json:"properties,omitempty"`
	Evaluations []testprotocol.Evaluation `json:"evaluations,omitempty"`
	Error       string                    `json:"error,omitempty"`
}

type ProgramCampaignReport struct {
	Project      ProjectTest      `json:"project_test"`
	CampaignSeed uint64           `json:"campaign_seed"`
	Seeds        []int64          `json:"simulation_seeds"`
	Runs         int              `json:"runs"`
	ElapsedNS    int64            `json:"elapsed_ns"`
	Exhaustive   bool             `json:"exhaustive"`
	Stop         string           `json:"stop"`
	Remaining    int              `json:"remaining"`
	Histories    []ProgramHistory `json:"histories,omitempty"`
	Verdicts     []Verdict        `json:"verdicts,omitempty"`
}

// ParseSimulationSeeds parses a comma-separated list of seeds and inclusive ranges.
func ParseSimulationSeeds(spec string) ([]int64, error) {
	var seeds []int64
	for _, item := range strings.Split(spec, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			return nil, fmt.Errorf("empty simulation seed")
		}
		startText, endText, hasRange := strings.Cut(item, "-")
		start, err := strconv.ParseInt(startText, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid simulation seed %q", item)
		}
		end := start
		if hasRange {
			end, err = strconv.ParseInt(endText, 10, 64)
			if err != nil || end < start {
				return nil, fmt.Errorf("invalid simulation seed range %q", item)
			}
		}
		if end-start > 10000 {
			return nil, fmt.Errorf("simulation seed range %q is too large", item)
		}
		for seed := start; seed <= end; seed++ {
			seeds = append(seeds, seed)
		}
	}
	if len(seeds) == 0 {
		return nil, errors.New("at least one simulation seed is required")
	}
	return seeds, nil
}

// RunProgram runs a bounded campaign over an ordinary Go test workload.
func RunProgram(ctx context.Context, request Request) (Summary, error) {
	options := request.Program
	if options == nil {
		return Summary{}, errors.New("fuzz requires a program request")
	}
	if options.Runs < 1 || options.WallTime <= 0 || len(options.Seeds) == 0 {
		return Summary{}, errors.New("fuzz requires positive run and wall budgets and a simulation seed")
	}
	worker, err := prepareProgramWorker(ctx, options.Project)
	if err != nil {
		return Summary{}, err
	}
	if options.Output != "" {
		if err := os.MkdirAll(options.Output, 0o755); err != nil {
			return Summary{}, err
		}
	}
	if options.FaultProfile != nil {
		if err := options.FaultProfile.ValidateFeatures(worker.Identity.Features); err != nil {
			return Summary{}, err
		}
	}
	resolved := *options
	resolved.Project = worker.Target
	campaign := runProgramCampaign(ctx, worker, resolved)
	summary := NewSummary("fuzz", 0, "")
	if campaign.Stop == "wall-time-limit" {
		summary = NewSummary("fuzz", 2, "campaign stopped at the wall-time limit")
	}
	for _, history := range campaign.Histories {
		if history.Error != "" {
			summary = NewSummary("fuzz", 2, "campaign incomplete: "+history.Error)
			break
		}
	}
	summary.Program = &campaign
	summary.Verdicts = campaign.Verdicts
	for _, property := range catalogFromVerdicts(campaign.Verdicts) {
		summary.Required = append(summary.Required, property)
	}
	return summary, nil
}

func catalogFromVerdicts(verdicts []Verdict) []string {
	names := make([]string, 0, len(verdicts))
	for _, verdict := range verdicts {
		names = append(names, verdict.Name)
	}
	return names
}

func runProgramCampaign(ctx context.Context, worker *programWorker, options ProgramRequest) (report ProgramCampaignReport) {
	report = ProgramCampaignReport{
		Project: options.Project, CampaignSeed: options.CampaignSeed,
		Seeds: slices.Clone(options.Seeds),
	}
	started := time.Now()
	defer func() { report.ElapsedNS = time.Since(started).Nanoseconds() }()
	ctx, cancel := context.WithTimeout(ctx, options.WallTime)
	defer cancel()
	inputSeed := options.InputSeed
	if inputSeed == 0 {
		inputSeed = options.CampaignSeed
	}
	var catalog programCatalog
	for run := 0; run < options.Runs; run++ {
		if ctx.Err() != nil {
			report.Stop = "wall-time-limit"
			report.Remaining = options.Runs - run
			break
		}
		seed := options.Seeds[run%len(options.Seeds)]
		history := ProgramHistory{Seed: seed, InputSeed: inputSeed}
		result, err := worker.run(ctx, testprotocol.WorkloadRequest{
			Version:   testprotocol.WorkloadVersion,
			Test:      worker.Target.Name,
			Seed:      seed,
			InputSeed: inputSeed,
			Mode:      testprotocol.ModeSearch,
		})
		report.Runs++
		if err != nil {
			history.Error = err.Error()
		} else if err := catalog.merge(result.Program.Properties); err != nil {
			history.Error = err.Error()
			report.Stop = "rejected-catalog"
		} else {
			history.Decisions = result.Program.Decisions
			history.Properties = result.Program.Properties
			history.Evaluations = result.Program.Evaluations
		}
		report.Histories = append(report.Histories, history)
		if history.Error != "" {
			break
		}
	}
	report.Verdicts = aggregateProgramVerdicts(catalog.properties, report.Histories, report.Stop == "")
	if report.Stop == "" {
		report.Stop = "run-limit"
	}
	return report
}
