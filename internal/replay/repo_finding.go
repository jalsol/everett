//go:build !sim

package replay

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type RepoFinding struct {
	Origin       string             `json:"origin"`
	Target       string             `json:"target"`
	FailureClass string             `json:"failure_class"`
	Signature    ViolationSignature `json:"signature"`
	Discovery    Artifact           `json:"discovery"`
	Replays      []Artifact         `json:"replays,omitempty"`
	Confirmed    bool               `json:"confirmed"`
	Diagnostic   string             `json:"diagnostic,omitempty"`
}

func repoArtifactFor(target RepoTarget, caseData RepoCaseData, workspace *repoWorkspace, worker *repoWorker, attempt repoAttemptResult, failure *repoFailure) Artifact {
	buildDigest := attempt.BuildDigest
	if buildDigest == "" {
		buildDigest = worker.Digest
	}
	revision := attempt.ReplayRevision
	if revision == "" {
		revision = worker.Digest
	}
	artifact := Artifact{
		Identity: Identity{
			TestID: target.ID, BuildDigest: buildDigest, ReplayRevision: revision,
			Toolchain:     worker.Identity.Toolchain,
			Target:        worker.Identity.SimulationOS + "/" + worker.Identity.SimulationArch,
			Features:      append([]string(nil), worker.Identity.Features...),
			FixtureDigest: workspace.SourceDigest, Seed: caseData.Seed, Trace: repositoryTrace,
		},
		Repo: &RepoArtifact{
			Version: repoArtifactVersion, Generator: repoGeneratorVersion,
			Target: target, Case: caseData,
			ModuleDir: workspace.OriginalDir, ModulePath: workspace.ModulePath,
			Pattern: workspace.Pattern, WorkDir: workspace.WorkDir, Output: workspace.Output,
			SourceDigest: workspace.SourceDigest, HarnessDigest: workspace.harnessDigestFor(target.Package),
			Resolved: attempt.Requests, Events: attempt.Events,
			Startup: attempt.Startup, StartupError: attempt.StartupError,
		},
	}
	if failure != nil {
		artifact.Repo.FailureClass = failure.Class
		artifact.Repo.FailureSignature = failure.Signature
	}
	return artifact
}

func saveRepoFinding(finding RepoFinding, directory string, number int) (FindingReport, error) {
	report := FindingReport{
		Signature: finding.Signature, Confirmed: finding.Confirmed, Diagnostic: finding.Diagnostic,
		Origin: finding.Origin, Target: finding.Target, FailureClass: finding.FailureClass,
	}
	base := filepath.Join(directory, fmt.Sprintf("finding-%d", number))
	report.Evidence = base + "-evidence.json"
	report.Artifact = base + ".json"
	data, err := finding.Discovery.encode()
	if err != nil {
		return report, err
	}
	if err := os.WriteFile(report.Artifact, data, 0o600); err != nil {
		return report, err
	}
	report.Replay = []string{"everett", "replay", "--mode", "exact", report.Artifact}
	evidence, err := json.MarshalIndent(finding, "", "  ")
	if err != nil {
		return report, err
	}
	return report, os.WriteFile(report.Evidence, evidence, 0o600)
}
