//go:build !sim

package replay

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/jalsol/everett/internal/testprotocol"
	"github.com/jalsol/everett/scenario"
)

var (
	errIncompatible    = errors.New("incompatible replay")
	errMissingEvidence = errors.New("missing replay evidence")
	errReproducibility = errors.New("reproducibility failure")
)

// ReplayProgram replays a saved program artifact in exact or regression mode.
func ReplayProgram(ctx context.Context, request Request) (Summary, error) {
	if request.Mode != "exact" && request.Mode != "regression" {
		return NewSummary("replay", 2, "replay requires exact or regression mode"), nil
	}
	artifact, err := readArtifact(request.Artifact)
	if err != nil {
		return Summary{}, err
	}
	target := artifact.Program.Test
	suite, err := discoverTests(ctx, target.Package, target.Name)
	if err != nil {
		return Summary{}, err
	}
	if len(suite.tests) != 1 {
		return Summary{}, fmt.Errorf("cannot locate %s in %s", target.Name, target.Package)
	}
	workspace, err := prepareRepoWorkspace(ctx, suite.module, ".gosim/findings")
	if err != nil {
		return Summary{}, err
	}
	defer workspace.close()
	if artifact.Program.Auto != nil {
		var paths []string
		for _, dep := range artifact.Identity.CrashDeps {
			paths = append(paths, dep.Path)
		}
		if err := workspace.instrument(ctx, target.Package, paths...); err != nil {
			return Summary{}, err
		}
	}
	if request.Mode == "exact" && !slices.Equal(workspace.dependencies, artifact.Identity.CrashDeps) {
		return NewSummary("replay", 2, "crash dependency identity changed"), nil
	}
	worker, err := suite.worker(ctx, workspace, target)
	if err != nil {
		return Summary{}, err
	}
	if request.Mode == "exact" && (worker.Digest != artifact.Identity.BuildDigest || (artifact.Identity.SourceDigest != "" && worker.SourceDigest != artifact.Identity.SourceDigest)) {
		return NewSummary("replay", 2, "build digest changed"), nil
	}
	return executeProgramReplay(ctx, request.Mode, artifact, worker.Identity.Features, worker.run), nil
}

func executeProgramReplay(ctx context.Context, mode string, reference Artifact, features []string, run programRunFunc) Summary {
	if reference.Program == nil {
		return NewSummary("replay", 2, "artifact does not contain a program run")
	}
	request := testprotocol.WorkloadRequest{
		Auto:         autoPlan(reference.Program.Auto),
		Version:      testprotocol.WorkloadVersion,
		Test:         reference.Program.Test.Name,
		Seed:         reference.Program.Seed,
		InputSeed:    reference.Program.InputSeed,
		Mode:         testprotocol.ModeReplay,
		Properties:   slices.Clone(reference.Program.Properties),
		Decisions:    slices.Clone(reference.Program.Decisions),
		Features:     slices.Clone(features),
		FaultProfile: reference.Program.FaultProfile,
	}
	result, err := run(ctx, request)
	if err != nil {
		summary := NewSummary("replay", 2, err.Error())
		summary.Mode = mode
		return summary
	}
	if result.Program.Skipped {
		return NewSummary("replay", 2, "test skipped")
	}
	current := programArtifact(result)
	verdicts := result.Program.Verdicts
	switch mode {
	case "exact":
		if err := verifyProgramExact(reference, current); err != nil {
			summary := NewSummary("replay", 2, err.Error())
			summary.Mode = mode
			return summary
		}
	case "regression":
		verdicts, err = verifyProgramRegression(reference, current)
		if err != nil {
			summary := NewSummary("replay", 2, err.Error())
			summary.Mode = mode
			return summary
		}
	default:
		return NewSummary("replay", 2, "replay requires exact or regression mode")
	}
	code, reason := programVerdictResult(verdicts)
	summary := NewSummary("replay", code, reason)
	summary.Mode = mode
	summary.Artifact = &current
	summary.Verdicts = verdicts
	for _, verdict := range verdicts {
		summary.Required = append(summary.Required, verdict.Name)
	}
	return summary
}

func verifyProgramExact(reference, actual Artifact) error {
	if reference.Program == nil || actual.Program == nil {
		return fmt.Errorf("%w: missing program evidence", errMissingEvidence)
	}
	before, after := reference.Program, actual.Program
	if !compatibleProgramIdentity(reference.Identity, actual.Identity) {
		return fmt.Errorf("%w: build, simulator or seed identity changed", errIncompatible)
	}
	if before.Test != after.Test || before.Seed != after.Seed {
		return fmt.Errorf("%w: test or seed changed", errIncompatible)
	}
	if !reflect.DeepEqual(before.Decisions, after.Decisions) {
		return fmt.Errorf("%w: input decisions changed", errIncompatible)
	}
	if !reflect.DeepEqual(before.FaultProfile, after.FaultProfile) {
		return fmt.Errorf("%w: fault profile changed", errIncompatible)
	}
	if before.Invalid != "" || after.Invalid != "" {
		return fmt.Errorf("%w: incomplete program run", errMissingEvidence)
	}
	if before.Checksum == "" || after.Checksum == "" {
		return fmt.Errorf("%w: program execution checksum", errMissingEvidence)
	}
	if !reflect.DeepEqual(before.Faults, after.Faults) {
		return fmt.Errorf("%w: injected faults changed", errReproducibility)
	}
	if !reflect.DeepEqual(before.Auto, after.Auto) ||
		!reflect.DeepEqual(before.Evaluations, after.Evaluations) ||
		!reflect.DeepEqual(before.CrashChecks, after.CrashChecks) ||
		!reflect.DeepEqual(before.Events, after.Events) ||
		!reflect.DeepEqual(before.Coverage, after.Coverage) ||
		!reflect.DeepEqual(before.Guidance, after.Guidance) ||
		!reflect.DeepEqual(before.Pauses, after.Pauses) {
		return fmt.Errorf("%w: ordered program observations changed", errReproducibility)
	}
	if !reflect.DeepEqual(before.Verdicts, after.Verdicts) {
		return fmt.Errorf("%w: property verdicts changed", errReproducibility)
	}
	if before.Checksum != after.Checksum {
		return fmt.Errorf("%w: execution checksum changed", errReproducibility)
	}
	return nil
}

func verifyProgramRegression(reference, actual Artifact) ([]Verdict, error) {
	if reference.Program == nil || actual.Program == nil {
		return nil, fmt.Errorf("%w: missing program evidence", errMissingEvidence)
	}
	before, after := reference.Program, actual.Program
	if before.Test != after.Test || before.Seed != after.Seed ||
		!reflect.DeepEqual(before.Decisions, after.Decisions) ||
		!slices.Equal(before.Properties, after.Properties) ||
		!reflect.DeepEqual(before.FaultProfile, after.FaultProfile) {
		return nil, fmt.Errorf("%w: test, seed, inputs, catalog or fault profile changed", errIncompatible)
	}
	if before.Invalid != "" || after.Invalid != "" || after.Checksum == "" {
		return nil, fmt.Errorf("%w: incomplete program replay", errMissingEvidence)
	}
	if !sameAutoTarget(before.Auto, after.Auto) {
		return nil, fmt.Errorf("%w: automatic crash point changed", errIncompatible)
	}
	if len(before.CrashChecks) != len(after.CrashChecks) {
		return nil, fmt.Errorf("%w: crash checkpoint count changed", errIncompatible)
	}
	for i, check := range before.CrashChecks {
		current := after.CrashChecks[i]
		if check.Node != current.Node || check.MaxStates != current.MaxStates {
			return nil, fmt.Errorf("%w: crash checkpoint %d changed target or budget", errIncompatible, i+1)
		}
	}
	for _, previous := range before.Verdicts {
		if previous.Property == nil || previous.Property.Status != scenario.Violation {
			continue
		}
		// A fix can change the set of disk images. Recheck each current image
		// rather than assuming that a prior state number still identifies it.
		required := make(map[uint64]map[uint64]bool)
		for _, ev := range before.Evaluations {
			if ev.Property == previous.Name && ev.Checkpoint != 0 && required[ev.Checkpoint] == nil {
				required[ev.Checkpoint] = make(map[uint64]bool)
			}
		}
		for _, ev := range after.Evaluations {
			if seen := required[ev.Checkpoint]; seen != nil && ev.Property == previous.Name {
				seen[ev.State] = true
			}
		}
		for i, check := range after.CrashChecks {
			if seen := required[uint64(i+1)]; seen != nil && uint64(len(seen)) != check.Checked {
				return nil, fmt.Errorf("%w: property %s missing on a recovery state at checkpoint %d", errMissingEvidence, previous.Name, i+1)
			}
		}
		if !slices.ContainsFunc(after.Evaluations, func(evaluation testprotocol.Evaluation) bool {
			return evaluation.Property == previous.Name
		}) {
			return nil, fmt.Errorf("%w: previously violated property %s was not exercised", errMissingEvidence, previous.Name)
		}
	}
	return slices.Clone(after.Verdicts), nil
}

func programVerdictResult(verdicts []Verdict) (int, string) {
	if len(verdicts) == 0 {
		return 2, "missing required property evidence"
	}
	for _, verdict := range verdicts {
		if verdict.Property != nil && verdict.Property.Status == scenario.Violation {
			return 1, ""
		}
	}
	for _, verdict := range verdicts {
		if !verdict.Passed {
			status := "unexercised"
			if verdict.Property != nil {
				status = string(verdict.Property.Status)
			}
			return 2, fmt.Sprintf("required property %q is %s", verdict.Name, status)
		}
	}
	return 0, ""
}
