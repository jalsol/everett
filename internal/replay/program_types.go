package replay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/jalsol/everett/internal/testprotocol"
)

const (
	programArtifactVersion = 1
	programTrace           = "program-v1"
)

// ProgramRun is the recorded evidence for one ordinary-program execution.
type ProgramRun struct {
	Auto         *testprotocol.AutoTrace       `json:"auto,omitempty"`
	Skipped      bool                          `json:"skipped,omitempty"`
	Version      int                           `json:"version"`
	Test         ProjectTest                   `json:"test"`
	Seed         int64                         `json:"seed"`
	InputSeed    uint64                        `json:"input_seed"`
	Mode         string                        `json:"mode"`
	Decisions    []testprotocol.Decision       `json:"decisions,omitempty"`
	Properties   []testprotocol.Property       `json:"properties"`
	Evaluations  []testprotocol.Evaluation     `json:"evaluations,omitempty"`
	CrashChecks  []testprotocol.CrashCheck     `json:"crash_checks,omitempty"`
	Events       []testprotocol.LifecycleEvent `json:"events,omitempty"`
	Coverage     []testprotocol.CoveragePoint  `json:"coverage,omitempty"`
	Guidance     []testprotocol.GuidanceValue  `json:"guidance,omitempty"`
	Pauses       []testprotocol.FaultPause     `json:"pauses,omitempty"`
	FaultProfile *testprotocol.FaultProfile    `json:"fault_profile,omitempty"`
	Faults       []testprotocol.FaultInjection `json:"faults,omitempty"`
	Verdicts     []Verdict                     `json:"verdicts,omitempty"`
	Checksum     string                        `json:"checksum,omitempty"`
	Invalid      string                        `json:"invalid,omitempty"`
}

type ProgramResult struct {
	Identity Identity
	Program  ProgramRun
}

func (p *ProgramRun) checksum() string {
	copy := *p
	copy.Checksum = ""
	copy.Mode = ""
	copy.InputSeed = 0
	data, _ := json.Marshal(copy)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (p ProgramRun) validate() error {
	if p.Version != programArtifactVersion {
		return fmt.Errorf("unsupported program run version %d", p.Version)
	}
	if p.Test.Package == "" || p.Test.Name == "" {
		return fmt.Errorf("program run requires a package and test")
	}
	if p.Invalid != "" {
		return fmt.Errorf("program run is incomplete: %s", p.Invalid)
	}
	response := testprotocol.WorkloadResponse{
		Auto: p.Auto, Version: testprotocol.WorkloadVersion, Test: p.Test.Name,
		Properties: p.Properties, Decisions: p.Decisions, Evaluations: p.Evaluations,
		CrashChecks: p.CrashChecks, Events: p.Events, Coverage: p.Coverage, Guidance: p.Guidance,
		Pauses: p.Pauses, FaultProfile: p.FaultProfile, Faults: p.Faults,
	}
	if err := response.Validate(); err != nil {
		return fmt.Errorf("program run: %w", err)
	}
	if len(p.Verdicts) != len(p.Properties) {
		return fmt.Errorf("program run must report one verdict per declared property")
	}
	if p.Checksum == "" || p.Checksum != p.checksum() {
		return fmt.Errorf("program run checksum does not match its evidence")
	}
	return nil
}

func programFixtureDigest(target ProjectTest) string {
	data, _ := json.Marshal(target)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
