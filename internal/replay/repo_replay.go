//go:build !sim

package replay

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
)

// ReplayRepository reconstructs and reruns one saved repository case.
func ReplayRepository(ctx context.Context, mode string, reference Artifact) Summary {
	if mode != "exact" && mode != "regression" {
		return repoReplayError(mode, "replay requires exact or regression mode", nil)
	}
	repo := reference.Repo
	if repo == nil {
		return repoReplayError(mode, "artifact does not contain a repository case", nil)
	}
	currentDigest, err := repoSourceDigest(repo.ModuleDir, repo.Output)
	if err != nil {
		return repoReplayError(mode, err.Error(), repo)
	}
	if mode == "exact" && currentDigest != repo.SourceDigest {
		return repoReplayError(mode, "incompatible replay: repository source changed", repo)
	}
	pattern := repo.Pattern
	if pattern == "" {
		pattern = "./..."
	}
	workDir := repo.WorkDir
	if workDir == "" {
		workDir = repo.ModuleDir
	}
	inventory, err := discoverRepositoryIn(ctx, workDir, pattern)
	if err != nil {
		return repoReplayError(mode, err.Error(), repo)
	}
	var target *RepoTarget
	for index := range inventory.Targets {
		if inventory.Targets[index].ID == repo.Target.ID {
			target = &inventory.Targets[index]
			break
		}
	}
	if target == nil {
		return repoReplayError(mode, fmt.Sprintf("incompatible replay: target %s no longer exists", repo.Target.ID), repo)
	}
	var packageTargets []RepoTarget
	for _, candidate := range inventory.Targets {
		if candidate.Package == target.Package {
			packageTargets = append(packageTargets, candidate)
		}
	}
	output := repo.Output
	if output == "" {
		output = filepath.Join(repo.ModuleDir, ".gosim", "findings")
	}
	prepareTargets := packageTargets
	if mode == "exact" {
		prepareTargets = inventory.Targets
	}
	workspace, err := prepareRepoWorkspace(ctx, inventory, prepareTargets, output)
	if err != nil {
		return repoReplayError(mode, err.Error(), repo)
	}
	defer workspace.close()
	if mode == "exact" && workspace.harnessDigestFor(target.Package) != repo.HarnessDigest {
		return repoReplayError(mode, "incompatible replay: generated repository target changed", repo)
	}
	worker, err := prepareRepoWorker(ctx, workspace, target.Package)
	if err != nil {
		return repoReplayError(mode, err.Error(), repo)
	}
	if mode == "exact" {
		if worker.Digest != reference.Identity.BuildDigest ||
			worker.Identity.Toolchain != reference.Identity.Toolchain ||
			!slices.Equal(worker.Identity.Features, reference.Identity.Features) ||
			worker.Identity.SimulationOS+"/"+worker.Identity.SimulationArch != reference.Identity.Target {
			return repoReplayError(mode, "incompatible replay: build identity changed", repo)
		}
	}
	attempt := executeRepoAttempt(ctx, worker, *target, repo.Case, repoRunWallLimit)
	recorded := repoFailure{
		Origin: repo.Target.Origin, Target: repo.Target.ID,
		Class: repo.FailureClass, Signature: repo.FailureSignature,
	}
	hasRecorded := repo.FailureClass != "" && repo.FailureSignature != ""
	code := 2
	reason := ""
	switch mode {
	case "exact":
		switch {
		case attempt.Status != "completed":
			reason = "replay incomplete: " + attempt.Reason
		case hasRecorded && containsRepoFailure(attempt.Failures, recorded):
			code = 1
		case !hasRecorded && len(attempt.Failures) == 0:
			code = 0
		default:
			reason = "incompatible replay: recorded failure did not reproduce"
		}
	case "regression":
		switch {
		case attempt.Status != "completed":
			reason = "replay incomplete: " + attempt.Reason
		case hasRecorded && containsRepoFailure(attempt.Failures, recorded):
			code = 1
		case len(attempt.Failures) == 0:
			code = 0
		default:
			code = 1
		}
	}
	summary := NewSummary("replay", code, reason)
	summary.Mode = mode
	summary.Repository = repoReplayReport(repo, *target, attempt, mode)
	return summary
}

func repoReplayError(mode, reason string, repo *RepoArtifact) Summary {
	summary := NewSummary("replay", 2, reason)
	summary.Mode = mode
	if repo == nil {
		return summary
	}
	pattern := repo.Pattern
	if pattern == "" {
		pattern = "./..."
	}
	report := &RepoCampaignReport{
		Pattern: pattern, ModulePath: repo.ModulePath, Generator: repoGeneratorVersion,
		Seeds: []int64{repo.Case.Seed}, Budget: 1, Stop: "replay-" + mode,
	}
	targetReport := RepoTargetReport{
		ID: repo.Target.ID, Origin: repo.Target.Origin, Package: repo.Target.Package,
		Name: repo.Target.Name, Status: "incomplete", Reason: reason,
	}
	report.Targets = append(report.Targets, targetReport)
	report.Gaps = append(report.Gaps, RepoGap{
		Origin: repo.Target.Origin, Package: repo.Target.Package, Target: repo.Target.ID, Reason: reason,
	})
	summary.Repository = report
	return summary
}

func repoReplayReport(repo *RepoArtifact, target RepoTarget, attempt repoAttemptResult, mode string) *RepoCampaignReport {
	report := &RepoCampaignReport{
		Pattern: repo.Pattern, ModulePath: repo.ModulePath, Generator: repoGeneratorVersion,
		Seeds: []int64{repo.Case.Seed}, Runs: 1, Budget: 1, DiscoverOnly: false,
		Stop: "replay-" + mode,
	}
	targetReport := RepoTargetReport{
		ID: target.ID, Origin: target.Origin, Package: target.Package, Name: target.Name,
		Status: attempt.Status, Reason: attempt.Reason, Attempts: 1, Seeds: []int64{repo.Case.Seed},
	}
	state := &repoTargetState{
		target: target, routes: make(map[string]*RepoRouteReport),
	}
	for _, route := range target.Routes {
		packagePath := route.Package
		if packagePath == "" {
			packagePath = target.Package
		}
		state.routes[route.Pattern] = &RepoRouteReport{
			Route: route.Pattern, Method: route.Method, Path: route.Path,
			Package: packagePath, Target: target.ID,
		}
	}
	// Reuse the campaign's route accounting for the single replay attempt.
	updateRepoRoutes(state, attempt)
	keys := make([]string, 0, len(state.routes))
	for key := range state.routes {
		keys = append(keys, key)
	}
	sortStrings(keys)
	for _, key := range keys {
		targetReport.Routes = append(targetReport.Routes, *state.routes[key])
	}
	report.Targets = append(report.Targets, targetReport)
	report.Routes = append(report.Routes, targetReport.Routes...)
	if attempt.Reason != "" {
		report.Gaps = append(report.Gaps, RepoGap{
			Origin: target.Origin, Package: target.Package, Target: target.ID, Reason: attempt.Reason,
		})
	}
	return report
}

func updateRepoRoutes(state *repoTargetState, attempt repoAttemptResult) {
	for _, request := range attempt.Requests {
		if request.Skipped {
			continue
		}
		for _, route := range state.target.Routes {
			if route.Method != "" && request.Method != route.Method {
				continue
			}
			if repoPathMatchesPattern(route.Path, request.Path) {
				state.routes[route.Pattern].Attempted++
			}
		}
	}
	for _, event := range attempt.Events {
		if event.Kind != "entry" {
			continue
		}
		if route, ok := state.routes[event.Route]; ok {
			route.Reached++
		}
	}
}

func sortStrings(values []string) {
	slices.Sort(values)
}
