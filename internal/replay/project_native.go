//go:build !sim

package replay

import (
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
	"github.com/jalsol/everett/scenario"
)

// RunProject compiles a project's ordinary Go tests once and explores a
// registered test by starting a fresh test process for each candidate order.
func RunProject(ctx context.Context, request Request, target ProjectTest) (Summary, error) {
	if !strings.HasPrefix(target.Name, "Test") || strings.Contains(target.Name, "/") {
		return Summary{}, fmt.Errorf("select one top-level Go test, for example --test TestOrder")
	}
	if target.Package == "" {
		target.Package = "."
	}
	list := exec.CommandContext(ctx, "go", "list", "-json", "--", target.Package)
	var listErrors limitedTestLog
	list.Stderr = &listErrors
	data, err := list.Output()
	if err != nil {
		return Summary{}, fmt.Errorf("resolve test package %q: %w: %s", target.Package, err, listErrors.String())
	}
	var pkg struct{ Dir, ImportPath string }
	if err := json.Unmarshal(data, &pkg); err != nil || pkg.Dir == "" || pkg.ImportPath == "" {
		return Summary{}, fmt.Errorf("--package must resolve to exactly one Go package")
	}
	target.Package = pkg.ImportPath
	dir, err := os.MkdirTemp("", "everett-project-")
	if err != nil {
		return Summary{}, err
	}
	defer os.RemoveAll(dir)

	binary := filepath.Join(dir, "project.test.exe")
	build := exec.CommandContext(ctx, "go", "test", "-c", "-trimpath", "-buildvcs=false", "-o", binary, ".")
	build.Dir = pkg.Dir
	var buildLog limitedTestLog
	build.Stdout, build.Stderr = &buildLog, &buildLog
	if err := build.Run(); err != nil {
		return Summary{}, fmt.Errorf("build Go tests: %w: %s", err, buildLog.String())
	}
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		return Summary{}, fmt.Errorf("read Go test binary: %w", err)
	}
	file, err := os.Open(binary)
	if err != nil {
		return Summary{}, err
	}
	hash := sha256.New()
	_, err = io.Copy(hash, file)
	file.Close()
	if err != nil {
		return Summary{}, err
	}
	identity := Identity{TestID: target.Name, BuildDigest: hex.EncodeToString(hash.Sum(nil)),
		ReplayRevision: "go-test-v1", Trace: "go-test-v1", Toolchain: info.GoVersion,
		Target: runtime.GOOS + "/" + runtime.GOARCH}
	input := Scenario{Version: artifactVersion, Project: &target}
	identity.FixtureDigest = input.fixtureDigest()
	request.Search.Input = input

	run := func(ctx context.Context, input Scenario, seed int64) (Artifact, error) {
		if input.Project == nil || *input.Project != target {
			return Artifact{}, fmt.Errorf("%w: project package or test changed", errIncompatible)
		}
		runIdentity := identity
		runIdentity.Seed = seed
		return runProjectTest(ctx, dir, pkg.Dir, binary, input, runIdentity)
	}
	if request.Command == "replay" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
	}
	return executeRequest(ctx, request, run), nil
}

func runProjectTest(ctx context.Context, workDir, packageDir, binary string, input Scenario, identity Identity) (Artifact, error) {
	dir, err := os.MkdirTemp(workDir, "schedule-")
	if err != nil {
		return Artifact{}, err
	}
	defer os.RemoveAll(dir)

	request := testprotocol.Request{Frontier: input.Frontier}
	for _, decision := range input.Decisions {
		request.Choices = append(request.Choices, decision.Action)
	}
	data, err := json.Marshal(request)
	if err != nil {
		return Artifact{}, err
	}
	requestPath, responsePath := filepath.Join(dir, "request.json"), filepath.Join(dir, "response.json")
	if err := os.WriteFile(requestPath, data, 0o600); err != nil {
		return Artifact{}, err
	}

	cmd := exec.CommandContext(ctx, binary, "-test.run=^"+regexp.QuoteMeta(input.Project.Name)+"$")
	cmd.Dir = packageDir
	cmd.Env = append(cmd.Environ(), testprotocol.RequestEnv+"="+requestPath, testprotocol.ResponseEnv+"="+responsePath)
	var output limitedTestLog
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Artifact{}, ctx.Err()
		}
		return Artifact{}, fmt.Errorf("run %s: %w: %s", input.Project.Name, err, output.String())
	}

	response, err := os.Open(responsePath)
	if os.IsNotExist(err) {
		return Artifact{}, fmt.Errorf("%s did not call scenario.RunTest", input.Project.Name)
	}
	if err != nil {
		return Artifact{}, err
	}
	defer response.Close()
	data, err = io.ReadAll(io.LimitReader(response, maxArtifactBytes+1))
	if err != nil {
		return Artifact{}, err
	}
	var result testprotocol.Response
	if len(data) > maxArtifactBytes || decodeJSON(data, &result) != nil || result.Test != input.Project.Name {
		return Artifact{}, fmt.Errorf("invalid or oversized response from %s", input.Project.Name)
	}

	a := Artifact{Identity: identity, Scenario: input}
	a.Scenario.Frontier = result.Frontier || result.Invalid != ""
	a.Expected.Frontier, a.Expected.Invalid = result.Frontier, result.Invalid
	emit := func(record Record) {
		record.Sequence = len(a.Expected.Records) + 1
		a.Expected.Records = append(a.Expected.Records, record)
	}
	for i, step := range result.Steps {
		if len(step.Options) == 0 || !slices.IsSorted(step.Options) {
			return Artifact{}, fmt.Errorf("invalid options at decision %d", i+1)
		}
		emit(Record{Boundary: &Boundary{ID: i + 1, Choices: step.Options}})
		if step.Chosen != "" {
			if i >= len(input.Decisions) || step.Chosen != input.Decisions[i].Action || !slices.Contains(step.Options, step.Chosen) {
				return Artifact{}, fmt.Errorf("test selected an unexpected action at decision %d", i+1)
			}
			emit(Record{Chosen: &input.Decisions[i]})
		} else if !result.Frontier || i != len(input.Decisions) || i+1 != len(result.Steps) {
			return Artifact{}, fmt.Errorf("test returned an unexpected frontier at decision %d", i+1)
		}
	}
	if !a.Scenario.Frontier {
		if len(result.Steps) != len(input.Decisions) {
			return Artifact{}, fmt.Errorf("test did not execute the complete order")
		}
		status, detail := scenario.Satisfied, "check passed"
		if result.Failed {
			status, detail = scenario.Violation, result.Failure
		}
		a.Expected.Verdicts = []Verdict{{Name: input.Project.Name, Exercised: true, Passed: !result.Failed,
			Property: &scenario.Verdict{Property: input.Project.Name, Status: status, Detail: detail}}}
	}
	data, err = json.Marshal(a.Expected)
	if err != nil {
		return Artifact{}, err
	}
	checksum := sha256.Sum256(data)
	a.Expected.Checksum = hex.EncodeToString(checksum[:])
	return a, nil
}

type limitedTestLog struct{ strings.Builder }

func (log *limitedTestLog) Write(p []byte) (int, error) {
	limit := min(len(p), max(0, maxLogBytes-log.Len()))
	log.Builder.Write(p[:limit])
	return len(p), nil
}
