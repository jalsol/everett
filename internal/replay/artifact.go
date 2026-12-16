package replay

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"

	"github.com/jalsol/everett/scenario"
)

const (
	artifactVersion  = 1
	maxInputBytes    = 16 * 1024
	maxArtifactBytes = 512 * 1024
	maxDecisions     = 128

	observe = "observe"
)

type Fixture struct {
	BatchRecord string `json:"batch_record"`
	NewRecord   string `json:"new_record"`
	Stall       bool   `json:"stall,omitempty"`
}

type Decision struct {
	Action string `json:"action"`
	Record string `json:"record"`
}

type ProjectTest struct {
	Package string `json:"package"`
	Name    string `json:"name"`
}

type Scenario struct {
	Version   int            `json:"version"`
	Fixture   Fixture        `json:"fixture"`
	Frontier  bool           `json:"frontier,omitempty"`
	Overlap   *OverlapConfig `json:"overlap,omitempty"`
	Project   *ProjectTest   `json:"project_test,omitempty"`
	Decisions []Decision     `json:"decisions"`
}

type Identity struct {
	TestID         string   `json:"test_id"`
	BuildDigest    string   `json:"build_digest"`
	ReplayRevision string   `json:"replay_revision"`
	Toolchain      string   `json:"toolchain"`
	Target         string   `json:"target"`
	Features       []string `json:"features"`
	FixtureDigest  string   `json:"fixture_digest"`
	Seed           int64    `json:"seed"`
	Trace          string   `json:"trace"`
}

type Boundary struct {
	ID      int      `json:"id"`
	Choices []string `json:"choices"`
}

type Observation struct {
	Kind    string          `json:"kind"`
	Records []string        `json:"records"`
	Event   *scenario.Event `json:"event,omitempty"`
}

type Record struct {
	Sequence    int          `json:"sequence"`
	VirtualNS   int64        `json:"virtual_ns"`
	Boundary    *Boundary    `json:"boundary,omitempty"`
	Chosen      *Decision    `json:"chosen,omitempty"`
	Observation *Observation `json:"observation,omitempty"`
}

type Verdict struct {
	Name      string            `json:"name"`
	Exercised bool              `json:"exercised"`
	Passed    bool              `json:"passed"`
	Property  *scenario.Verdict `json:"property,omitempty"`
}

type Evidence struct {
	Records  []Record  `json:"records"`
	Verdicts []Verdict `json:"verdicts"`
	Checksum string    `json:"checksum"`
	Frontier bool      `json:"frontier,omitempty"`
	Invalid  string    `json:"invalid,omitempty"`
}

type Artifact struct {
	Identity Identity    `json:"identity"`
	Scenario Scenario    `json:"scenario"`
	Expected Evidence    `json:"expected"`
	Program  *ProgramRun `json:"program,omitempty"`
}

func (f Fixture) digest() string {
	data, _ := json.Marshal(f) // Fixture contains only strings.
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s Scenario) fixtureDigest() string {
	if s.Project != nil {
		data, _ := json.Marshal(s.Project)
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}
	if s.Overlap == nil {
		return s.Fixture.digest()
	}
	data, _ := json.Marshal(s.Overlap)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func decodeJSON(data []byte, dst any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return fmt.Errorf("expected exactly one JSON value")
	}
	return nil
}

func (s Scenario) validate() error {
	if s.Version != artifactVersion {
		return fmt.Errorf("unsupported scenario version %d", s.Version)
	}
	if s.Project != nil {
		if s.Overlap != nil || s.Project.Package == "" || s.Project.Name == "" ||
			len(s.Decisions) > maxDecisions || (!s.Frontier && len(s.Decisions) == 0) {
			return fmt.Errorf("invalid project test scenario or decision count")
		}
		for _, decision := range s.Decisions {
			if decision.Action == "" || decision.Record != "" {
				return fmt.Errorf("invalid project test decision %q", decision.Action)
			}
		}
		return nil
	}
	if s.Overlap != nil {
		return s.validateOverlap()
	}
	if s.Frontier {
		return fmt.Errorf("frontier discovery requires the overlap fixture")
	}
	isRecord := func(record string) bool {
		return len(record) == 1 && record[0] >= 'A' && record[0] <= 'Z'
	}
	if !isRecord(s.Fixture.BatchRecord) {
		return fmt.Errorf("fixture.batch_record must be one uppercase ASCII letter")
	}
	if !isRecord(s.Fixture.NewRecord) || s.Fixture.NewRecord == s.Fixture.BatchRecord {
		return fmt.Errorf("fixture.new_record must be a distinct uppercase ASCII letter")
	}
	if len(s.Decisions) == 0 || len(s.Decisions) > maxDecisions {
		return fmt.Errorf("decisions must contain 1 to %d steps", maxDecisions)
	}
	for i, decision := range s.Decisions {
		switch decision.Action {
		case observe:
			if decision.Record != s.Fixture.BatchRecord || i == len(s.Decisions)-1 {
				return fmt.Errorf("decisions[%d]: observation needs the batch record and a later completion", i)
			}
		case commitFirst, ackFirst:
			if decision.Record != s.Fixture.NewRecord || i != len(s.Decisions)-1 {
				return fmt.Errorf("decisions[%d]: completion needs the new record and must end the history", i)
			}
		default:
			return fmt.Errorf("decisions[%d].action: unknown action %q", i, decision.Action)
		}
	}
	return nil
}

func encodeScenario(s Scenario) ([]byte, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(s)
}

func decodeScenario(data []byte) (Scenario, error) {
	var s Scenario
	if len(data) > maxInputBytes {
		return s, fmt.Errorf("scenario exceeds %d bytes", maxInputBytes)
	}
	if err := decodeJSON(data, &s); err != nil {
		return s, fmt.Errorf("scenario: %w", err)
	}
	return s, s.validate()
}

func (a Artifact) validate() error {
	if a.Program != nil {
		if a.Scenario.Version != 0 {
			return fmt.Errorf("artifact cannot contain both scenario and program sections")
		}
		if err := a.Program.validate(); err != nil {
			return err
		}
		if a.Identity.TestID != a.Program.Test.Name || a.Identity.Seed != a.Program.Seed ||
			a.Identity.Trace != programTrace || a.Identity.FixtureDigest != programFixtureDigest(a.Program.Test) {
			return fmt.Errorf("program identity does not match program metadata")
		}
		return nil
	}
	if err := a.Scenario.validate(); err != nil {
		return err
	}
	if a.Identity.FixtureDigest != a.Scenario.fixtureDigest() {
		return fmt.Errorf("identity.fixture_digest does not match scenario.fixture")
	}
	return nil
}

func (a Artifact) encode() ([]byte, error) {
	if err := a.validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(a)
	if len(data) > maxArtifactBytes {
		return nil, fmt.Errorf("artifact exceeds %d bytes", maxArtifactBytes)
	}
	return data, err
}

func decodeArtifact(data []byte) (Artifact, error) {
	var a Artifact
	if len(data) > maxArtifactBytes {
		return a, fmt.Errorf("artifact exceeds %d bytes", maxArtifactBytes)
	}
	if err := decodeJSON(data, &a); err != nil {
		return a, fmt.Errorf("artifact: %w", err)
	}
	return a, a.validate()
}
