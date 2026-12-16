//go:build !sim

package replay

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
)

func TestProgramConfirmFindingAndInspect(t *testing.T) {
	discovery := programTestResult(testprotocol.WorkloadRequest{
		Version: testprotocol.WorkloadVersion, Test: "TestProgram", Seed: 5, InputSeed: 7,
		Mode: testprotocol.ModeSearch,
	}, ProgramRun{
		Decisions:    []testprotocol.Decision{{Kind: testprotocol.InputInt, Min: 1, Max: 5, Int: 2}},
		Properties:   []testprotocol.Property{{ID: "p", Kind: "always"}},
		Evaluations:  []testprotocol.Evaluation{{Property: "p", Kind: "always", Condition: false}},
		FaultProfile: &testprotocol.FaultProfile{Version: testprotocol.FaultProfileVersion},
	})
	signature := ViolationSignature{Property: "p", Detail: "assertion failed in 1 of 1 evaluations"}
	replayRun := func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
		program := discovery.Program
		if request.Mode == testprotocol.ModeReplay {
			return programTestResult(request, program), nil
		}
		return ProgramResult{}, nil
	}
	finding := confirmProgramFinding(context.Background(), replayRun, discovery, signature)
	if !finding.Confirmed || len(finding.Replays) != 2 || finding.Diagnostic != "" {
		t.Fatalf("finding not confirmed: %+v", finding)
	}
	report, err := saveProgramFinding(finding, t.TempDir(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if report.Artifact == "" || len(report.Replay) != 5 || report.Replay[0] != "everett" || report.Replay[3] != "exact" {
		t.Fatalf("finding report: %+v", report)
	}
	inspected := Inspect(report.Artifact)
	if inspected.Artifact == nil || inspected.Artifact.Program == nil {
		t.Fatalf("inspect: %+v", inspected)
	}
	program := inspected.Artifact.Program
	if program.Test.Name != "TestProgram" || program.Seed != 5 || len(program.Decisions) != 1 ||
		program.FaultProfile == nil || len(program.Verdicts) != 1 || program.Checksum == "" {
		t.Fatalf("inspected program: %+v", program)
	}
}

func TestProgramFindingRequiresIdenticalReplays(t *testing.T) {
	discovery := programTestResult(testprotocol.WorkloadRequest{
		Version: testprotocol.WorkloadVersion, Test: "TestProgram", Seed: 5, InputSeed: 7,
		Mode: testprotocol.ModeSearch,
	}, ProgramRun{
		Properties:  []testprotocol.Property{{ID: "p", Kind: "always"}},
		Evaluations: []testprotocol.Evaluation{{Property: "p", Kind: "always", Condition: false}},
	})
	signature := ViolationSignature{Property: "p", Detail: "assertion failed in 1 of 1 evaluations"}
	replayRun := func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
		program := discovery.Program
		program.Coverage = []testprotocol.CoveragePoint{{Name: "different"}}
		return programTestResult(request, program), nil
	}
	finding := confirmProgramFinding(context.Background(), replayRun, discovery, signature)
	if finding.Confirmed || finding.Diagnostic == "" {
		t.Fatalf("divergent replay confirmed: %+v", finding)
	}
}

func TestProgramArtifactRejectsInvalidOrOversizedRuns(t *testing.T) {
	discovery := programTestResult(testprotocol.WorkloadRequest{
		Version: testprotocol.WorkloadVersion, Test: "TestProgram", Seed: 5, InputSeed: 7,
		Mode: testprotocol.ModeSearch,
	}, ProgramRun{
		Decisions:   []testprotocol.Decision{{Kind: testprotocol.InputInt, Min: 1, Max: 5, Int: 2}},
		Properties:  []testprotocol.Property{{ID: "p", Kind: "always"}},
		Evaluations: []testprotocol.Evaluation{{Property: "p", Kind: "always", Condition: true}},
	})
	artifact := programArtifact(discovery)
	data, err := artifact.encode()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeArtifact(data)
	if err != nil || decoded.Program == nil || decoded.Program.Checksum != discovery.Program.Checksum {
		t.Fatalf("program artifact roundtrip: %+v, %v", decoded.Program, err)
	}
	badVersion := programArtifact(discovery)
	badVersion.Program.Version = 2
	if _, err := badVersion.encode(); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("invalid version: %v", err)
	}
	badFault := programArtifact(discovery)
	badFault.Program.FaultProfile = &testprotocol.FaultProfile{
		Version: testprotocol.FaultProfileVersion, Classes: []testprotocol.FaultClass{{Class: "unknown"}},
	}
	badFault.Program.Checksum = badFault.Program.checksum()
	if _, err := badFault.encode(); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("unknown fault class: %v", err)
	}
	badChecksum := programArtifact(discovery)
	badChecksum.Program.Checksum = "not-a-checksum"
	if _, err := badChecksum.encode(); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("bad checksum: %v", err)
	}
	if _, err := decodeArtifact(bytes.Repeat([]byte{' '}, maxArtifactBytes+1)); err == nil {
		t.Fatal("oversized artifact was accepted")
	}
	badIdentity := programArtifact(discovery)
	badIdentity.Identity.Seed = 6
	if _, err := badIdentity.encode(); err == nil {
		t.Fatal("program identity mismatch was accepted")
	}
}

func TestRetainProgramFindings(t *testing.T) {
	discovery := programTestResult(testprotocol.WorkloadRequest{
		Version: testprotocol.WorkloadVersion, Test: "TestProgram", Seed: 5, InputSeed: 7,
		Mode: testprotocol.ModeSearch,
	}, ProgramRun{
		Properties:  []testprotocol.Property{{ID: "p", Kind: "always"}},
		Evaluations: []testprotocol.Evaluation{{Property: "p", Kind: "always", Condition: false}},
	})
	campaign := ProgramCampaignReport{
		Project: ProjectTest{Package: "example.com/program/product", Name: "TestProgram"},
		Histories: []ProgramHistory{{
			Seed: discovery.Program.Seed, InputSeed: discovery.Program.InputSeed,
			Program: &discovery.Program, Identity: &discovery.Identity,
		}},
		Stop: "run-limit", ElapsedNS: 1,
	}
	replayRun := func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
		return programTestResult(request, discovery.Program), nil
	}
	start := time.Now()
	reports, err := retainProgramFindings(context.Background(), replayRun, campaign, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || !reports[0].Confirmed || time.Since(start) > time.Second {
		t.Fatalf("retained findings: %+v", reports)
	}
}
