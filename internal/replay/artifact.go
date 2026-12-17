package replay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/jalsol/everett/scenario"
)

const maxArtifactBytes = 512 * 1024

type ProjectTest struct {
	Package string `json:"package"`
	Name    string `json:"name"`
}

type CrashDependency struct {
	Path        string `json:"path"`
	Version     string `json:"version"`
	Replacement string `json:"replacement,omitempty"`
}

type Identity struct {
	CrashDeps      []CrashDependency `json:"crash_deps,omitempty"`
	TestID         string            `json:"test_id"`
	SourceDigest   string            `json:"source_digest,omitempty"`
	BuildDigest    string            `json:"build_digest"`
	ReplayRevision string            `json:"replay_revision"`
	Toolchain      string            `json:"toolchain"`
	Target         string            `json:"target"`
	Features       []string          `json:"features"`
	FixtureDigest  string            `json:"fixture_digest"`
	Seed           int64             `json:"seed"`
	Trace          string            `json:"trace"`
}

type Verdict struct {
	Name      string            `json:"name"`
	Exercised bool              `json:"exercised"`
	Passed    bool              `json:"passed"`
	Property  *scenario.Verdict `json:"property,omitempty"`
}

type Artifact struct {
	Identity Identity        `json:"identity"`
	Program  *ProgramRun     `json:"program,omitempty"`
	Repo     json.RawMessage `json:"repo,omitempty"`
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

func (a Artifact) validate() error {
	if a.Repo != nil {
		return fmt.Errorf("legacy repository artifact: use the original Everett version to replay this finding")
	}
	if a.Program == nil {
		return fmt.Errorf("artifact does not contain a program run")
	}
	if err := a.Program.validate(); err != nil {
		return err
	}
	if len(a.Identity.CrashDeps) > 0 {
		if a.Program.Auto == nil || a.Identity.SourceDigest == "" {
			return fmt.Errorf("crash dependencies require automatic replay evidence and a source digest")
		}
		for i, dep := range a.Identity.CrashDeps {
			if dep.Path == "" || dep.Version == "" || (i > 0 && a.Identity.CrashDeps[i-1].Path >= dep.Path) {
				return fmt.Errorf("invalid or unordered crash dependency %q", dep.Path)
			}
		}
	}
	if a.Identity.TestID != a.Program.Test.Name || a.Identity.Seed != a.Program.Seed ||
		a.Identity.Trace != programTrace || a.Identity.FixtureDigest != programFixtureDigest(a.Program.Test) {
		return fmt.Errorf("program identity does not match program metadata")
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
