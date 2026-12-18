//go:build !sim

package replay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
)

const programRunWallLimit = 2 * time.Second

type metatestHandshake struct {
	Protocol       int    `json:"protocol"`
	IdentityDigest string `json:"identity_digest"`
	Toolchain      string `json:"toolchain"`
}

type metatestRunConfig struct {
	Test     string
	Seed     int64
	ExtraEnv []string
	Simtrace string
}

type metatestRunResult struct {
	Seed           int64
	Checksum       []byte
	Failed         bool
	LogOutput      []byte
	Err            string
	BuildDigest    string
	ReplayRevision string
}

// run starts a fresh GoSim worker for one workload request and records its evidence.
func (w *programWorker) run(ctx context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
	if request.Version == 0 {
		request.Version = testprotocol.WorkloadVersion
	}
	if request.Test == "" {
		request.Test = w.Target.Name
	}
	if request.Mode == "" {
		request.Mode = testprotocol.ModeSearch
	}
	if request.Test != w.Target.Name {
		return ProgramResult{}, fmt.Errorf("workload request selects %q, not %q", request.Test, w.Target.Name)
	}
	data, err := testprotocol.EncodeWorkloadRequest(request)
	if err != nil {
		return ProgramResult{}, err
	}
	runCtx, cancel := context.WithTimeout(ctx, programRunWallLimit)
	defer cancel()
	cmd := newCommand(runCtx, w.Binary, "-metatest")
	cmd.Dir = w.PackageDir
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return ProgramResult{}, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return ProgramResult{}, err
	}
	var diagnostics limitedTestLog
	cmd.Stderr = &diagnostics
	if err := cmd.Start(); err != nil {
		return ProgramResult{}, fmt.Errorf("start GoSim worker: %w", err)
	}
	encoder, decoder := json.NewEncoder(stdin), json.NewDecoder(stdout)
	closePipes := func() {
		_ = stdin.Close()
		_ = stdout.Close()
	}
	incomplete := func(format string, args ...any) (ProgramResult, error) {
		closePipes()
		_ = cmd.Wait()
		if runCtx.Err() != nil {
			return ProgramResult{}, fmt.Errorf("incomplete worker run: %w", runCtx.Err())
		}
		message := fmt.Sprintf(format, args...)
		if details := bytes.TrimSpace([]byte(diagnostics.String())); len(details) != 0 {
			message += ": " + string(details)
		}
		return ProgramResult{}, fmt.Errorf("incomplete worker run: %s", message)
	}

	var hello metatestHandshake
	if err := decoder.Decode(&hello); err != nil {
		return incomplete("handshake: %v", err)
	}
	if hello.Protocol != 3 || hello.IdentityDigest != w.Digest || hello.Toolchain != w.Identity.Toolchain {
		return incomplete("handshake identity mismatch: %+v", hello)
	}
	if err := encoder.Encode(hello); err != nil {
		return incomplete("handshake reply: %v", err)
	}
	if err := encoder.Encode(&metatestRunConfig{
		Test: request.Test, Seed: request.Seed,
		ExtraEnv: []string{testprotocol.WorkloadRequestEnv + "=" + string(data)},
	}); err != nil {
		return incomplete("run request: %v", err)
	}
	var result metatestRunResult
	if err := decoder.Decode(&result); err != nil {
		return incomplete("run result: %v", err)
	}
	if err := stdin.Close(); err != nil {
		_ = stdout.Close()
		_ = cmd.Wait()
		return ProgramResult{}, fmt.Errorf("close GoSim worker input: %w", err)
	}
	_ = stdout.Close()
	if err := cmd.Wait(); err != nil {
		return ProgramResult{}, fmt.Errorf("incomplete worker run: %w", err)
	}
	if runCtx.Err() != nil {
		return ProgramResult{}, fmt.Errorf("incomplete worker run: %w", runCtx.Err())
	}
	if result.Seed != request.Seed || result.BuildDigest != w.Digest || result.ReplayRevision == "" {
		return ProgramResult{}, errors.New("incomplete worker run: result identity mismatch")
	}
	var response testprotocol.WorkloadResponse
	skipped := !result.Failed && repoTestSkipped(result.LogOutput, request.Test)
	if bytes.Contains(result.LogOutput, []byte(testprotocol.WorkloadResponseMarker)) {
		response, err = testprotocol.MarkedWorkloadResponse(result.LogOutput)
		if err != nil {
			return ProgramResult{}, fmt.Errorf("incomplete worker run: %w", err)
		}
		if result.Failed || result.Err != "" {
			return ProgramResult{}, fmt.Errorf("SDK worker failed: %s", result.Err)
		}
	} else {
		// GoSim v0.9.2 spells its panic abort "paniced". Treat other
		// worker errors (including virtual timeouts) as incomplete.
		if result.Err != "" && result.Err != "test failed" && result.Err != "paniced" {
			if _, _, _, ok := repoRuntimeDiagnostic(result.Err); !ok {

				return ProgramResult{}, fmt.Errorf("incomplete worker run: %s", result.Err)
			}
		}
		result.Failed = result.Failed || result.Err != ""
		response.Test = request.Test
		detail := ""
		if result.Failed {
			detail = repoTestFailureSignature(result.LogOutput, request.Test, result.Err)
			if value, simulator, ok := repoUncaughtPanic(result.LogOutput); ok {
				if simulator {
					return ProgramResult{}, fmt.Errorf("incomplete worker run: simulator limitation: %s", value)
				}
				detail = "panic: " + value
			} else if class, _, msg, ok := repoRuntimeDiagnostic(string(result.LogOutput) + "\n" + result.Err); ok {
				detail = class + ": " + msg
			}
		}
		response.Properties = []testprotocol.Property{{ID: "go-test", Kind: "always"}}
		response.Evaluations = []testprotocol.Evaluation{{Property: "go-test", Kind: "always", Condition: !result.Failed, Detail: detail}}
	}
	if response.Test != w.Target.Name {
		return ProgramResult{}, errors.New("incomplete worker run: response test name mismatch")
	}
	if response.Invalid != "" {
		return ProgramResult{}, fmt.Errorf("incomplete worker run: %s", response.Invalid)
	}
	if request.Auto != nil && (response.Auto == nil || response.Auto.Plan != *request.Auto) {
		return ProgramResult{}, errors.New("automatic exploration requires an instrumented scenario workload")
	}
	program := ProgramRun{
		Auto:         response.Auto,
		Version:      programArtifactVersion,
		Skipped:      skipped,
		Test:         w.Target,
		Seed:         request.Seed,
		InputSeed:    request.InputSeed,
		Mode:         request.Mode,
		Decisions:    response.Decisions,
		Properties:   response.Properties,
		Evaluations:  response.Evaluations,
		CrashChecks:  response.CrashChecks,
		Events:       response.Events,
		Coverage:     response.Coverage,
		Guidance:     response.Guidance,
		Pauses:       response.Pauses,
		FaultProfile: response.FaultProfile,
		Faults:       response.Faults,
	}
	program.Verdicts = aggregateProgramVerdicts(response.Properties, []ProgramHistory{{
		Properties: response.Properties, Evaluations: response.Evaluations,
	}}, true)
	program.Checksum = program.checksum()
	identity := Identity{
		CrashDeps:   w.dependencies,
		TestID:      w.Target.Name,
		BuildDigest: result.BuildDigest, SourceDigest: w.SourceDigest,
		ReplayRevision: result.ReplayRevision,
		Toolchain:      w.Identity.Toolchain,
		Target:         w.Identity.SimulationOS + "/" + w.Identity.SimulationArch,
		Features:       append([]string(nil), w.Identity.Features...),
		FixtureDigest:  programFixtureDigest(w.Target),
		Seed:           request.Seed,
		Trace:          programTrace,
	}
	return ProgramResult{Identity: identity, Program: program}, nil
}
