//go:build !sim

package replay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/jalsol/everett/internal/testprotocol"
)

// ProgramRun is the recorded evidence for one ordinary-program execution.
type ProgramRun struct {
	Version      int                           `json:"version"`
	Test         ProjectTest                   `json:"test"`
	Seed         int64                         `json:"seed"`
	InputSeed    uint64                        `json:"input_seed"`
	Mode         string                        `json:"mode"`
	Decisions    []testprotocol.Decision       `json:"decisions,omitempty"`
	Properties   []testprotocol.Property       `json:"properties"`
	Evaluations  []testprotocol.Evaluation     `json:"evaluations,omitempty"`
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
	data, _ := json.Marshal(copy)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func programFixtureDigest(target ProjectTest) string {
	data, _ := json.Marshal(target)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
