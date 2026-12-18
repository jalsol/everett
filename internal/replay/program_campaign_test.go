//go:build !sim

package replay

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
)

func programTestResult(request testprotocol.WorkloadRequest, program ProgramRun) ProgramResult {
	program.Version = programArtifactVersion
	program.Test = ProjectTest{Package: "example.com/program/product", Name: "TestProgram"}
	program.Seed = request.Seed
	program.InputSeed = request.InputSeed
	program.Mode = request.Mode
	if program.Properties == nil {
		program.Properties = []testprotocol.Property{{ID: "p", Kind: "always"}}
	}
	if program.Evaluations == nil {
		program.Evaluations = []testprotocol.Evaluation{{Property: "p", Kind: "always", Condition: true}}
	}
	program.Verdicts = aggregateProgramVerdicts(program.Properties, []ProgramHistory{{
		Properties: program.Properties, Evaluations: program.Evaluations,
	}}, true)
	program.Checksum = program.checksum()
	identity := Identity{
		TestID: "TestProgram", BuildDigest: "build", ReplayRevision: "rev",
		Toolchain: "go1.26.12", Target: "linux/amd64", Features: []string{"rt"},
		FixtureDigest: programFixtureDigest(program.Test), Seed: request.Seed, Trace: programTrace,
	}
	return ProgramResult{Identity: identity, Program: program}
}

func TestProgramCampaignDeterministicFixedBudget(t *testing.T) {
	run := func(record func(testprotocol.WorkloadRequest) ProgramRun) programRunFunc {
		return func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
			return programTestResult(request, record(request)), nil
		}
	}
	script := func(request testprotocol.WorkloadRequest) ProgramRun {
		program := ProgramRun{
			Coverage: []testprotocol.CoveragePoint{{Name: fmt.Sprintf("seed-%d", request.Seed)}},
			Guidance: []testprotocol.GuidanceValue{{Name: "depth", Kind: "number", Direction: "higher", Number: float64(request.Seed)}},
		}
		if len(request.Decisions) == 0 {
			program.Decisions = []testprotocol.Decision{{Kind: testprotocol.InputInt, Min: 1, Max: 9, Int: 1}}
		} else {
			program.Decisions = slices.Clone(request.Decisions)
		}
		return program
	}
	options := ProgramRequest{
		Project:      ProjectTest{Package: "example.com/program/product", Name: "TestProgram"},
		CampaignSeed: 7, Seeds: []int64{1, 2, 3}, Runs: 6, WallTime: 5 * time.Second, Policy: Guided,
	}
	first := runProgramCampaignWith(context.Background(), options.Project, []string{"rt"}, options, run(script))
	second := runProgramCampaignWith(context.Background(), options.Project, []string{"rt"}, options, run(script))
	first.ElapsedNS, second.ElapsedNS = 0, 0
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("fixed-budget campaigns differed:\n%+v\n%+v", first, second)
	}
	if first.Runs != 6 || first.Stop != "run-limit" || first.Exhaustive || first.Remaining < 1 {
		t.Fatalf("campaign budget report: %+v", first)
	}
	if len(first.Coverage.CoveragePoints) == 0 || len(first.Coverage.Seeds) == 0 || first.Coverage.InputDecisions == 0 {
		t.Fatalf("campaign coverage: %+v", first.Coverage)
	}
}

func TestDecisionKeyDistinguishesValues(t *testing.T) {
	first := testprotocol.Decision{Kind: testprotocol.InputInt, Min: 1, Max: 9, Int: 1}
	second := testprotocol.Decision{Kind: testprotocol.InputInt, Min: 1, Max: 9, Int: 2}
	if decisionKey(first) == decisionKey(second) {
		t.Fatal("different integer decisions share a coverage key")
	}
}

func TestProgramCampaignPrioritizesEvidence(t *testing.T) {
	for _, useGuidance := range []bool{false, true} {
		t.Run(fmt.Sprintf("guidance=%v", useGuidance), func(t *testing.T) {
			var requests []testprotocol.WorkloadRequest
			runIndex := 0
			run := func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
				requests = append(requests, request)
				program := ProgramRun{}
				switch runIndex {
				case 0:
					program.Decisions = []testprotocol.Decision{{Kind: testprotocol.InputInt, Min: 1, Max: 9, Int: 1}}
				case 1:
					program.Decisions = []testprotocol.Decision{
						{Kind: testprotocol.InputInt, Min: 1, Max: 9, Int: 2},
						{Kind: testprotocol.InputInt, Min: 1, Max: 9, Int: 3},
						{Kind: testprotocol.InputInt, Min: 1, Max: 9, Int: 4},
						{Kind: testprotocol.InputInt, Min: 1, Max: 9, Int: 5},
					}
					if useGuidance {
						program.Guidance = []testprotocol.GuidanceValue{{Name: "depth", Kind: "number", Direction: "higher", Number: 100}}
					} else {
						program.Coverage = []testprotocol.CoveragePoint{{Name: "new-point"}}
					}
				default:
					program.Decisions = slices.Clone(request.Decisions)
				}
				runIndex++
				return programTestResult(request, program), nil
			}
			options := ProgramRequest{
				Project:      ProjectTest{Package: "example.com/program/product", Name: "TestProgram"},
				CampaignSeed: 3, Seeds: []int64{1, 2, 3}, Runs: 3, WallTime: time.Second, Policy: Guided,
			}
			report := runProgramCampaignWith(context.Background(), options.Project, []string{"rt"}, options, run)
			if report.Runs != 3 || len(requests) != 3 {
				t.Fatalf("campaign did not finish: %+v", report)
			}
			// Run 2 selected the second corpus entry, whose tape had four decisions.
			if got := len(requests[2].Decisions); got < 3 {
				t.Fatalf("guided selection mutated a shorter parent tape: %d decisions (%v)", got, requests[2].Decisions)
			}
		})
	}
}

func TestProgramCampaignSamplesFreshWithoutEvidence(t *testing.T) {
	var requests []testprotocol.WorkloadRequest
	run := func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
		requests = append(requests, request)
		program := ProgramRun{Decisions: []testprotocol.Decision{{Kind: testprotocol.InputInt, Min: 1, Max: 9, Int: 1}}}
		return programTestResult(request, program), nil
	}
	options := ProgramRequest{
		Project:      ProjectTest{Package: "example.com/program/product", Name: "TestProgram"},
		CampaignSeed: 5, Seeds: []int64{1}, Runs: 5, WallTime: time.Second, Policy: Guided,
	}
	report := runProgramCampaignWith(context.Background(), options.Project, []string{"rt"}, options, run)
	if report.Runs != 5 || len(requests) != 5 {
		t.Fatalf("campaign did not finish: %+v", report)
	}
	seenSeeds := map[uint64]bool{}
	for i, request := range requests {
		if len(request.Decisions) != 0 {
			t.Fatalf("run %d reused a tape without evidence: %v", i, request.Decisions)
		}
		if seenSeeds[request.InputSeed] {
			t.Fatalf("run %d reused input seed %d", i, request.InputSeed)
		}
		seenSeeds[request.InputSeed] = true
	}
}

func TestProgramCampaignPropertyViolationGuidesExploration(t *testing.T) {
	var requests []testprotocol.WorkloadRequest
	runIndex := 0
	run := func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
		requests = append(requests, request)
		program := ProgramRun{
			Properties:  []testprotocol.Property{{ID: "p", Kind: "always"}},
			Evaluations: []testprotocol.Evaluation{{Property: "p", Kind: "always", Condition: runIndex != 0}},
			Decisions:   []testprotocol.Decision{{Kind: testprotocol.InputInt, Min: 1, Max: 9, Int: 1}},
		}
		if len(request.Decisions) > 0 {
			program.Decisions = slices.Clone(request.Decisions)
		}
		runIndex++
		return programTestResult(request, program), nil
	}
	options := ProgramRequest{
		Project:      ProjectTest{Package: "example.com/program/product", Name: "TestProgram"},
		CampaignSeed: 1, Seeds: []int64{1}, Runs: 3, WallTime: time.Second, Policy: Guided,
	}
	report := runProgramCampaignWith(context.Background(), options.Project, []string{"rt"}, options, run)
	if report.Runs != 3 || len(requests) != 3 {
		t.Fatalf("campaign did not finish: %+v", report)
	}
	if len(requests[1].Decisions) == 0 {
		t.Fatalf("a property violation did not guide a mutation: %+v", requests)
	}
}

func TestProgramCampaignReportsRemainingWork(t *testing.T) {
	run := func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
		program := ProgramRun{Decisions: slices.Clone(request.Decisions)}
		if len(program.Decisions) == 0 {
			program.Decisions = []testprotocol.Decision{{Kind: testprotocol.InputInt, Min: 0, Max: 1, Int: 0}}
		}
		return programTestResult(request, program), nil
	}
	options := ProgramRequest{
		Project:      ProjectTest{Package: "example.com/program/product", Name: "TestProgram"},
		CampaignSeed: 1, Seeds: []int64{4}, Runs: 2, WallTime: time.Second, Policy: Uniform,
	}
	report := runProgramCampaignWith(context.Background(), options.Project, []string{"rt"}, options, run)
	if report.Stop != "run-limit" || report.Exhaustive || report.Remaining < 1 {
		t.Fatalf("exhausted budget report: %+v", report)
	}
	if report.Runs != 2 || len(report.Coverage.Seeds) != 1 || report.Coverage.Seeds[0] != 4 {
		t.Fatalf("environment coverage: %+v", report)
	}
}

func TestProgramCampaignRejectsCatalogChange(t *testing.T) {
	runIndex := 0
	run := func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
		program := ProgramRun{Decisions: []testprotocol.Decision{{Kind: testprotocol.InputInt, Min: 1, Max: 2, Int: 1}}}
		if runIndex == 1 {
			program.Properties = []testprotocol.Property{{ID: "p", Kind: "sometimes"}}
		}
		runIndex++
		return programTestResult(request, program), nil
	}
	options := ProgramRequest{
		Project:      ProjectTest{Package: "example.com/program/product", Name: "TestProgram"},
		CampaignSeed: 1, Seeds: []int64{1}, Runs: 3, WallTime: time.Second, Policy: Guided,
	}
	report := runProgramCampaignWith(context.Background(), options.Project, []string{"rt"}, options, run)
	if report.Stop != "rejected-catalog" || report.Runs != 2 || len(report.Histories) != 2 ||
		report.Histories[1].Error == "" {
		t.Fatalf("catalog change campaign: %+v", report)
	}
}
