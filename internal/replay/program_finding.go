//go:build !sim

package replay

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/jalsol/everett/internal/testprotocol"
)

type ViolationSignature struct {
	Property string   `json:"property"`
	Trigger  string   `json:"trigger,omitempty"`
	Affected []string `json:"affected,omitempty"`
	Detail   string   `json:"detail,omitempty"`
}

type ProgramFinding struct {
	Signature  ViolationSignature `json:"signature"`
	Discovery  Artifact           `json:"discovery"`
	Replays    []Artifact         `json:"replays,omitempty"`
	Confirmed  bool               `json:"confirmed"`
	Diagnostic string             `json:"diagnostic,omitempty"`
}

func programArtifact(result ProgramResult) Artifact {
	program := result.Program
	return Artifact{Identity: result.Identity, Program: &program}
}

func programViolations(program ProgramRun) []ViolationSignature {
	var result []ViolationSignature
	for _, verdict := range program.Verdicts {
		if verdict.Property == nil || verdict.Property.Status != "violation" {
			continue
		}
		signature := ViolationSignature{Property: verdict.Name}
		signature.Detail = verdict.Property.Detail
		for _, e := range program.Evaluations {
			if e.Property == verdict.Name && !e.Condition && e.Detail != "" {
				signature.Detail = e.Detail
				break
			}
		}
		result = append(result, signature)
	}
	return result
}

func hasProgramViolation(program ProgramRun, want ViolationSignature) bool {
	return slices.ContainsFunc(programViolations(program), func(signature ViolationSignature) bool {
		return signature.Property == want.Property && signature.Detail == want.Detail
	})
}

func compareProgramEvidence(discovery, replay ProgramResult) error {
	if !compatibleProgramIdentity(discovery.Identity, replay.Identity) {
		return fmt.Errorf("%w: program identity changed", errIncompatible)
	}
	if discovery.Program.Checksum == "" || replay.Program.Checksum == "" {
		return fmt.Errorf("%w: program execution checksum", errMissingEvidence)
	}
	if discovery.Program.Checksum != replay.Program.Checksum {
		return fmt.Errorf("%w: program evidence changed", errReproducibility)
	}
	return nil
}

func compatibleProgramIdentity(left, right Identity) bool {
	return slices.Equal(left.CrashDeps, right.CrashDeps) && left.TestID == right.TestID && left.BuildDigest == right.BuildDigest &&
		(left.SourceDigest == "" || left.SourceDigest == right.SourceDigest) &&
		left.ReplayRevision == right.ReplayRevision && left.Toolchain == right.Toolchain &&
		left.Target == right.Target && slices.Equal(left.Features, right.Features) &&
		left.FixtureDigest == right.FixtureDigest && left.Seed == right.Seed &&
		left.Trace == right.Trace
}

func programReplayRequest(discovery ProgramResult) testprotocol.WorkloadRequest {
	return testprotocol.WorkloadRequest{
		Auto:         autoPlan(discovery.Program.Auto),
		Version:      testprotocol.WorkloadVersion,
		Test:         discovery.Program.Test.Name,
		Seed:         discovery.Program.Seed,
		InputSeed:    discovery.Program.InputSeed,
		Mode:         testprotocol.ModeReplay,
		Properties:   slices.Clone(discovery.Program.Properties),
		Decisions:    slices.Clone(discovery.Program.Decisions),
		Features:     slices.Clone(discovery.Identity.Features),
		FaultProfile: discovery.Program.FaultProfile,
	}
}

func confirmProgramFinding(ctx context.Context, run programRunFunc, discovery ProgramResult, signature ViolationSignature) ProgramFinding {
	finding := ProgramFinding{Signature: signature, Discovery: programArtifact(discovery)}
	if !hasProgramViolation(discovery.Program, signature) {
		finding.Diagnostic = "discovery did not exercise the requested violation"
		return finding
	}
	var replays []ProgramResult
	for attempt := 1; attempt <= 2; attempt++ {
		result, err := run(ctx, programReplayRequest(discovery))
		if err != nil {
			finding.Diagnostic = fmt.Sprintf("confirmation %d: %v", attempt, err)
			return finding
		}
		finding.Replays = append(finding.Replays, programArtifact(result))
		replays = append(replays, result)
		if err := compareProgramEvidence(discovery, result); err != nil {
			finding.Diagnostic = fmt.Sprintf("confirmation %d: %v", attempt, err)
			return finding
		}
	}
	if err := compareProgramEvidence(replays[0], replays[1]); err != nil {
		finding.Diagnostic = err.Error()
		return finding
	}
	finding.Confirmed = true
	return finding
}

func saveProgramFinding(finding ProgramFinding, directory string, number int) (FindingReport, error) {
	report := FindingReport{
		Signature: finding.Signature, Confirmed: finding.Confirmed, Diagnostic: finding.Diagnostic,
	}
	base := filepath.Join(directory, fmt.Sprintf("finding-%d", number))
	report.Evidence = base + "-evidence.json"
	data, err := finding.Discovery.encode()
	if err != nil {
		return report, err
	}
	report.Artifact = base + ".json"
	return writeFinding(report, data, finding)
}

func writeFinding(report FindingReport, data []byte, finding any) (FindingReport, error) {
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

func retainProgramFindings(ctx context.Context, run programRunFunc, campaign ProgramCampaignReport, output string) ([]FindingReport, error) {
	var reports []FindingReport
	var directory string
	for _, history := range campaign.Histories {
		if history.Error != "" || history.Program == nil || history.Identity == nil {
			continue
		}
		discovery := ProgramResult{Identity: *history.Identity, Program: *history.Program}
		for _, signature := range programViolations(discovery.Program) {
			finding := confirmProgramFinding(ctx, run, discovery, signature)
			if directory == "" {
				var err error
				directory, err = findingDirectory(output)
				if err != nil {
					return nil, err
				}
			}
			report, err := saveProgramFinding(finding, directory, len(reports)+1)
			if err != nil {
				return nil, err
			}
			reports = append(reports, report)
		}
	}
	return reports, nil
}
