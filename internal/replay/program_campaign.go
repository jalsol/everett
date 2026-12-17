//go:build !sim

package replay

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
	"github.com/jalsol/everett/scenario"
)

type Policy string

const (
	Uniform Policy = "uniform-v1"
	Guided  Policy = "guided-v1"
)

type ProgramRequest struct {
	CrashDeps    []string
	Auto         *testprotocol.AutoPlan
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
	Identity    *Identity                 `json:"identity,omitempty"`
	Program     *ProgramRun               `json:"program,omitempty"`
}

type ProgramCoverage struct {
	InputDecisions int      `json:"input_decisions"`
	CoveragePoints []string `json:"coverage_points,omitempty"`
	Faults         []string `json:"faults,omitempty"`
	Guidance       []string `json:"guidance,omitempty"`
	Seeds          []int64  `json:"simulation_seeds,omitempty"`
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
	Coverage     ProgramCoverage  `json:"coverage"`
	Policy       Policy           `json:"policy,omitempty"`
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

func programCampaignSummary(campaign *ProgramCampaignReport, findings []FindingReport) Summary {
	code, reason := programVerdictResult(campaign.Verdicts)
	confirmed := false
	for _, finding := range findings {
		confirmed = confirmed || finding.Confirmed
	}
	switch {
	case confirmed:
		code, reason = 1, ""
	case code == 1:
		code, reason = 2, "property violation was not confirmed"
	}
	for _, history := range campaign.Histories {
		if history.Error != "" && code != 1 {
			code, reason = 2, "campaign incomplete: "+history.Error
			break
		}
	}
	summary := NewSummary("fuzz", code, reason)
	summary.Program = campaign
	summary.Verdicts = campaign.Verdicts
	summary.Required = catalogFromVerdicts(campaign.Verdicts)
	summary.Findings = findings
	return summary
}

func catalogFromVerdicts(verdicts []Verdict) []string {
	names := make([]string, 0, len(verdicts))
	for _, verdict := range verdicts {
		names = append(names, verdict.Name)
	}
	return names
}

type programRunFunc func(context.Context, testprotocol.WorkloadRequest) (ProgramResult, error)

type programParent struct {
	decisions []testprotocol.Decision
	score     int
}

type programGuidanceState struct {
	kind      string
	direction string
	number    float64
	flag      bool
	json      string
	set       bool
}

func runProgramCampaignWith(ctx context.Context, target ProjectTest, features []string, options ProgramRequest, run programRunFunc) (report ProgramCampaignReport) {
	started := time.Now()
	defer func() { report.ElapsedNS = time.Since(started).Nanoseconds() }()
	ctx, cancel := context.WithTimeout(ctx, options.WallTime)
	defer cancel()
	step, finish := newSearch(target, features, options, run, &report)
	for report.Runs < options.Runs && report.Stop == "" {
		if ctx.Err() != nil {
			report.Stop = "wall-time-limit"
			break
		}
		step(ctx)
	}
	finish()
	return report
}

// Each selected test owns its corpus and catalog across round-robin turns.
func newSearch(target ProjectTest, features []string, options ProgramRequest, run programRunFunc, report *ProgramCampaignReport) (step func(context.Context), finish func()) {
	*report = ProgramCampaignReport{
		Project: target, CampaignSeed: options.CampaignSeed,
		Seeds: slices.Clone(options.Seeds), Policy: options.Policy,
		Exhaustive: false,
	}
	inputSeed := options.InputSeed
	if inputSeed == 0 {
		inputSeed = options.CampaignSeed
	}
	var auto crashSearch
	var catalog programCatalog
	var corpus []programParent
	seenCoverage := make(map[string]bool)
	seenFaults := make(map[string]bool)
	seenDecisions := make(map[string]bool)
	seenSeeds := make(map[int64]bool)
	guidance := make(map[string]programGuidanceState)
	step = func(ctx context.Context) {
		runIndex := report.Runs
		rng := rand.New(rand.NewPCG(options.CampaignSeed, uint64(runIndex+1)))
		runInputSeed := inputSeed
		var decisions []testprotocol.Decision
		// Without novelty evidence there is nothing to exploit, so keep
		// sampling fresh inputs. With evidence, mutate the corpus and reserve
		// periodic fresh samples for exploration.
		fresh := len(corpus) == 0 || runIndex%4 == 0 || !programHasSignal(corpus)
		if fresh {
			if runIndex > 0 {
				runInputSeed = inputSeed + uint64(runIndex)
			}
		} else {
			parent := selectProgramParent(corpus, runIndex, rng, options.Policy)
			decisions = mutateProgramDecisions(corpus[parent].decisions, rng)
		}
		seed := int64(options.CampaignSeed) + int64(runIndex)
		if len(options.Seeds) > 0 {
			seed = options.Seeds[runIndex%len(options.Seeds)]
		}
		req := testprotocol.WorkloadRequest{
			Version:      testprotocol.WorkloadVersion,
			Test:         target.Name,
			Seed:         seed,
			InputSeed:    runInputSeed,
			Mode:         testprotocol.ModeSearch,
			Properties:   catalog.properties,
			Decisions:    decisions,
			Features:     slices.Clone(features),
			FaultProfile: options.FaultProfile,
		}
		if options.Auto != nil {
			auto.prepare(&req, options)
		}
		seenSeeds[req.Seed] = true
		history := ProgramHistory{Seed: req.Seed, InputSeed: req.InputSeed}
		result, err := run(ctx, req)
		if err == nil && options.Auto != nil {
			err = auto.accept(&result.Program)
		}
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
			identity := result.Identity
			history.Identity = &identity
			program := result.Program
			history.Program = &program
			score := programRunNovelty(result.Program, seenCoverage, seenFaults, guidance)
			corpus = append(corpus, programParent{decisions: slices.Clone(result.Program.Decisions), score: score})
			for _, decision := range result.Program.Decisions {
				seenDecisions[decisionKey(decision)] = true
			}
		}
		report.Histories = append(report.Histories, history)
	}
	finish = func() {
		report.Verdicts = aggregateProgramVerdicts(catalog.properties, report.Histories, report.Stop == "")
		report.Coverage = programCoverage(seenDecisions, seenCoverage, seenFaults, guidance, seenSeeds)
		switch {
		case report.Stop != "":
		case report.Runs == options.Runs:
			report.Stop = "run-limit"
		}
		if options.Auto != nil {
			report.Remaining = 0
			if auto.discovery != nil {
				report.Remaining = len(auto.discovery.Auto.Points) - auto.next + 1
			}
			return
		}
		if report.Stop == "wall-time-limit" {
			remaining := options.Runs - report.Runs + len(corpus)
			if remaining < 1 {
				remaining = 1
			}
			report.Remaining = remaining
		} else if report.Stop == "run-limit" {
			report.Remaining = len(corpus)
			if report.Remaining < 1 {
				report.Remaining = 1
			}
		}
	}
	return step, finish
}

func programHasSignal(corpus []programParent) bool {
	for _, parent := range corpus {
		if parent.score > 0 {
			return true
		}
	}
	return false
}

func selectProgramParent(corpus []programParent, runIndex int, rng *rand.Rand, policy Policy) int {
	if len(corpus) == 1 {
		return 0
	}
	if policy == Uniform || runIndex%5 == 0 {
		return rng.IntN(len(corpus))
	}
	best := 0
	for i := 1; i < len(corpus); i++ {
		if corpus[i].score > corpus[best].score {
			best = i
		}
	}
	return best
}

func mutateProgramDecisions(decisions []testprotocol.Decision, rng *rand.Rand) []testprotocol.Decision {
	if len(decisions) == 0 {
		return nil
	}
	original := slices.Clone(decisions)
	out := slices.Clone(decisions)
	switch rng.IntN(4) {
	case 0:
		index := rng.IntN(len(out))
		out[index] = testprotocol.MutateDecision(out[index], rng)
	case 1:
		if len(out) > 1 {
			index := rng.IntN(len(out))
			out = slices.Delete(out, index, index+1)
		}
	case 2:
		if len(out) < testprotocol.MaxWorkloadDecisions {
			index := rng.IntN(len(out))
			copied := testprotocol.MutateDecision(out[index], rng)
			position := rng.IntN(len(out) + 1)
			out = slices.Insert(out, position, copied)
		}
	case 3:
		if len(out) > 1 {
			left, right := rng.IntN(len(out)), rng.IntN(len(out))
			out[left], out[right] = out[right], out[left]
		}
	}
	totalBytes := 0
	for _, decision := range out {
		totalBytes += len(decision.Bytes)
	}
	if totalBytes > testprotocol.MaxWorkloadByteLength {
		return original
	}
	return out
}

func programRunNovelty(program ProgramRun, seenCoverage, seenFaults map[string]bool, guidance map[string]programGuidanceState) int {
	score := 0
	for _, point := range program.Coverage {
		if !seenCoverage[point.Name] {
			seenCoverage[point.Name] = true
			score++
		}
	}
	for _, fault := range program.Faults {
		key := fault.Class + "@" + fault.Target
		if !seenFaults[key] {
			seenFaults[key] = true
			score++
		}
	}
	for _, value := range program.Guidance {
		if improvement, ok := guidanceImprovement(guidance, value); ok && improvement {
			score++
		}
	}
	for _, verdict := range program.Verdicts {
		if verdict.Property != nil && verdict.Property.Status == scenario.Violation {
			score++
		}
	}
	return score
}

func guidanceImprovement(state map[string]programGuidanceState, value testprotocol.GuidanceValue) (bool, bool) {
	previous, exists := state[value.Name]
	if !exists {
		state[value.Name] = programGuidanceState{
			kind: value.Kind, direction: value.Direction,
			number: value.Number, flag: value.Bool, json: string(value.JSON), set: true,
		}
		return true, true
	}
	improved := false
	switch value.Kind {
	case "number":
		if value.Direction == "higher" {
			improved = value.Number > previous.number
		} else {
			improved = value.Number < previous.number
		}
		if improved {
			previous.number = value.Number
		}
	case "bool":
		if value.Direction == "true" {
			improved = value.Bool && !previous.flag
		} else {
			improved = !value.Bool && previous.flag
		}
		if improved {
			previous.flag = value.Bool
		}
	case "json":
		improved = string(value.JSON) != previous.json
		if improved {
			previous.json = string(value.JSON)
		}
	}
	previous.kind, previous.direction = value.Kind, value.Direction
	state[value.Name] = previous
	return improved, true
}

func decisionKey(decision testprotocol.Decision) string {
	return fmt.Sprintf("%s:%d:%d:%s:%x", decision.Kind, decision.Min, decision.Max, decision.Choice, decision.Bytes)
}

func programCoverage(decisions, coverage, faults map[string]bool, guidance map[string]programGuidanceState, seeds map[int64]bool) ProgramCoverage {
	return ProgramCoverage{
		InputDecisions: len(decisions), CoveragePoints: sortedKeys(coverage),
		Faults: sortedKeys(faults), Guidance: sortedKeys(guidance), Seeds: sortedKeys(seeds),
	}
}

func sortedKeys[K cmp.Ordered, V any](values map[K]V) []K {
	keys := make([]K, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
