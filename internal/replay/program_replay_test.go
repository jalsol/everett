//go:build !sim

package replay

import (
	"context"
	"errors"
	"testing"

	"github.com/jalsol/everett/internal/testprotocol"
	"github.com/jalsol/everett/scenario"
)

func programReplayFixture() ProgramResult {
	return programTestResult(testprotocol.WorkloadRequest{
		Version: testprotocol.WorkloadVersion, Test: "TestProgram", Seed: 5, InputSeed: 7,
		Mode: testprotocol.ModeSearch,
	}, ProgramRun{
		Decisions:    []testprotocol.Decision{{Kind: testprotocol.InputInt, Min: 1, Max: 5, Int: 2}},
		Properties:   []testprotocol.Property{{ID: "p", Kind: "always"}},
		Evaluations:  []testprotocol.Evaluation{{Property: "p", Kind: "always", Condition: false}},
		FaultProfile: &testprotocol.FaultProfile{Version: testprotocol.FaultProfileVersion},
	})
}

func replayResult(request testprotocol.WorkloadRequest, program ProgramRun, build string) ProgramResult {
	result := programTestResult(request, program)
	result.Identity.BuildDigest = build
	return result
}

func TestProgramReplayExactAndRegression(t *testing.T) {
	discovery := programReplayFixture()
	reference := programArtifact(discovery)
	sameBuild := func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
		return replayResult(request, discovery.Program, "build"), nil
	}
	exact := executeProgramReplay(context.Background(), "exact", reference, discovery.Identity.Features, sameBuild)
	if exact.ExitCode != 1 || exact.Artifact == nil || exact.Artifact.Program == nil {
		t.Fatalf("exact replay of violation: %+v", exact)
	}
	changedBuild := func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
		return replayResult(request, discovery.Program, "fixed-build"), nil
	}
	if changedExact := executeProgramReplay(context.Background(), "exact", reference, discovery.Identity.Features, changedBuild); changedExact.ExitCode != 2 {
		t.Fatalf("exact replay accepted a changed build: %+v", changedExact)
	}
	fixed := discovery.Program
	fixed.Evaluations = []testprotocol.Evaluation{{Property: "p", Kind: "always", Condition: true}}
	regression := executeProgramReplay(context.Background(), "regression", reference, discovery.Identity.Features,
		func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
			return replayResult(request, fixed, "fixed-build"), nil
		})
	if regression.ExitCode != 0 || regression.Artifact == nil ||
		regression.Artifact.Identity.BuildDigest != "fixed-build" ||
		len(regression.Verdicts) != 1 || regression.Verdicts[0].Property.Status != scenario.Satisfied {
		t.Fatalf("regression replay of fix: %+v", regression)
	}
}

func TestProgramReplayRejectsMismatchAndIncomplete(t *testing.T) {
	discovery := programReplayFixture()
	reference := programArtifact(discovery)
	features := discovery.Identity.Features
	mismatched := discovery.Program
	mismatched.Decisions = []testprotocol.Decision{{Kind: testprotocol.InputInt, Min: 1, Max: 5, Int: 3}}
	for _, mode := range []string{"exact", "regression"} {
		summary := executeProgramReplay(context.Background(), mode, reference, features,
			func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
				return replayResult(request, mismatched, "build"), nil
			})
		if summary.ExitCode != 2 {
			t.Fatalf("%s replay accepted changed inputs: %+v", mode, summary)
		}
	}
	faultMismatch := discovery.Program
	faultMismatch.Faults = []testprotocol.FaultInjection{{Version: 1, Class: testprotocol.FaultNodeStop, Target: "n"}}
	summary := executeProgramReplay(context.Background(), "exact", reference, features,
		func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
			return replayResult(request, faultMismatch, "build"), nil
		})
	if summary.ExitCode != 2 {
		t.Fatalf("exact replay accepted changed faults: %+v", summary)
	}
	truncated := executeProgramReplay(context.Background(), "exact", reference, features,
		func(context.Context, testprotocol.WorkloadRequest) (ProgramResult, error) {
			return ProgramResult{}, errors.New("incomplete worker run: missing workload response frame")
		})
	if truncated.ExitCode != 2 || truncated.Error == "" {
		t.Fatalf("truncated replay was accepted: %+v", truncated)
	}
	unexercised := discovery.Program
	unexercised.Evaluations = []testprotocol.Evaluation{}
	summary = executeProgramReplay(context.Background(), "regression", reference, features,
		func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
			return replayResult(request, unexercised, "fixed-build"), nil
		})
	if summary.ExitCode != 2 {
		t.Fatalf("regression accepted a previously violated property that did not run: %+v", summary)
	}
}

func TestRegressionRequiresCrashEvidence(t *testing.T) {
	original := programReplayFixture()
	original.Program.CrashChecks = []testprotocol.CrashCheck{{Node: "store", MaxStates: 8, Checked: 1, Exhausted: true}}
	original.Program.Evaluations[0].Checkpoint = 1
	original.Program.Evaluations[0].State = 1
	original.Program.Checksum = original.Program.checksum()
	before := programArtifact(original)
	current := original
	current.Program.CrashChecks = []testprotocol.CrashCheck{{Node: "store", MaxStates: 8, Checked: 2, Exhausted: true}}
	after := programArtifact(current)
	if err := verifyProgramExact(before, after); !errors.Is(err, errReproducibility) {
		t.Fatalf("changed coverage: %v", err)
	}
	if _, err := verifyProgramRegression(before, after); !errors.Is(err, errMissingEvidence) {
		t.Fatalf("missing state: %v", err)
	}
	after.Program.CrashChecks[0].MaxStates = 4
	if _, err := verifyProgramRegression(before, after); !errors.Is(err, errIncompatible) {
		t.Fatalf("changed budget: %v", err)
	}
	after.Program.CrashChecks = nil
	if _, err := verifyProgramRegression(before, after); !errors.Is(err, errIncompatible) {
		t.Fatalf("missing checkpoint: %v", err)
	}
}
