//go:build !sim

package replay

import (
	"io"
	"os"
)

type Request struct {
	Command    string
	Mode       string
	Artifact   string
	Output     string
	Program    *ProgramRequest
	Repository *RepositoryRequest
}

type FindingReport struct {
	Signature    ViolationSignature `json:"signature"`
	Confirmed    bool               `json:"confirmed"`
	Evidence     string             `json:"evidence"`
	Artifact     string             `json:"artifact,omitempty"`
	Replay       []string           `json:"replay,omitempty"`
	Diagnostic   string             `json:"diagnostic,omitempty"`
	Origin       string             `json:"origin,omitempty"`
	Target       string             `json:"target,omitempty"`
	FailureClass string             `json:"failure_class,omitempty"`
}

type Summary struct {
	Version    int                    `json:"version"`
	Command    string                 `json:"command"`
	Mode       string                 `json:"mode,omitempty"`
	Result     string                 `json:"result"`
	ExitCode   int                    `json:"exit_code"`
	Error      string                 `json:"error,omitempty"`
	Artifact   *Artifact              `json:"artifact,omitempty"`
	Findings   []FindingReport        `json:"findings,omitempty"`
	Verdicts   []Verdict              `json:"verdicts,omitempty"`
	Required   []string               `json:"required,omitempty"`
	Program    *ProgramCampaignReport `json:"program,omitempty"`
	Repository *RepoCampaignReport    `json:"repository,omitempty"`
}

func NewSummary(command string, code int, reason string) Summary {
	name := map[int]string{0: "satisfied", 1: "violation", 2: "incomplete"}[code]
	return Summary{Version: 1, Command: command, Result: name, ExitCode: code, Error: reason}
}

func readArtifact(path string) (Artifact, error) {
	file, err := os.Open(path)
	if err != nil {
		return Artifact{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxArtifactBytes+1))
	if err != nil {
		return Artifact{}, err
	}
	return decodeArtifact(data)
}

// Inspect parses a program artifact without invoking a worker.
func Inspect(path string) Summary {
	artifact, err := readArtifact(path)
	if err != nil {
		return NewSummary("inspect", 2, err.Error())
	}
	summary := NewSummary("inspect", 0, "")
	summary.Result = "inspected"
	summary.Artifact = &artifact
	return summary
}

func findingDirectory(output string) (string, error) {
	if err := os.MkdirAll(output, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(output, "everett-")
}
