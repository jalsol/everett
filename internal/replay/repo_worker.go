//go:build !sim

package replay

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
)

const repoRunWallLimit = 5 * time.Second

type repoWorker struct {
	Package    string
	PackageDir string
	ModuleDir  string
	Binary     string
	Identity   gosimIdentity
	Digest     string
}

// prepareRepoWorker resolves a GoSim test worker for one package in the copy.
func prepareRepoWorker(ctx context.Context, workspace *repoWorkspace, packagePath string) (*repoWorker, error) {
	pkg, ok := workspace.Packages[packagePath]
	if !ok {
		return nil, fmt.Errorf("package %s is not part of the discovered module", packagePath)
	}
	relative, err := filepath.Rel(pkg.ModuleDir, pkg.Dir)
	if err != nil {
		return nil, err
	}
	packageDir := filepath.Join(workspace.Root, relative)
	worker := &repoWorker{Package: packagePath, PackageDir: packageDir, ModuleDir: workspace.Root}
	if err := worker.lookup(ctx); err != nil {
		if !isGosimCacheMiss(err) {
			return nil, err
		}
		build := exec.CommandContext(ctx, "go", "tool", "gosim", "build-tests", packagePath)
		build.Dir = workspace.Root
		build.Env = repoEnvironment()
		var output limitedTestLog
		build.Stdout, build.Stderr = &output, &output
		if err := build.Run(); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("build GoSim worker for %s: %w: %s", packagePath, err, strings.TrimSpace(output.String()))
		}
		if err := worker.lookup(ctx); err != nil {
			return nil, err
		}
	}
	return worker, nil
}

func (w *repoWorker) lookup(ctx context.Context) error {
	lookup := exec.CommandContext(ctx, "go", "tool", "gosim", "lookup-test", w.Package)
	lookup.Dir = w.ModuleDir
	lookup.Env = repoEnvironment()
	var output, diagnostics limitedTestLog
	lookup.Stdout, lookup.Stderr = &output, &diagnostics
	if err := lookup.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		message := strings.TrimSpace(diagnostics.String())
		if message == "" {
			message = strings.TrimSpace(output.String())
		}
		return fmt.Errorf("look up GoSim worker for %s: %w: %s", w.Package, err, message)
	}
	var result struct {
		Binary   string
		Sources  map[string]string
		Identity gosimIdentity
	}
	if err := json.Unmarshal([]byte(output.String()), &result); err != nil {
		return fmt.Errorf("decode GoSim worker lookup: %w: %s", err, strings.TrimSpace(output.String()))
	}
	if result.Binary == "" || result.Identity.Schema != 2 || result.Identity.Toolchain == "" || len(result.Identity.Features) == 0 {
		return fmt.Errorf("GoSim worker lookup for %s returned an incomplete identity", w.Package)
	}
	digest, err := result.Identity.digest()
	if err != nil {
		return err
	}
	w.Binary, w.Identity, w.Digest = result.Binary, result.Identity, digest
	return nil
}

type repoRunOutcome struct {
	Test           string
	Seed           int64
	Failed         bool
	Log            []byte
	Stderr         string
	Err            string
	BuildDigest    string
	ReplayRevision string
	TimedOut       bool
	WorkerLost     bool
	ProcessError   string
}

// runTest executes one named test in a fresh GoSim worker process.
func (w *repoWorker) runTest(ctx context.Context, name string, seed int64, extraEnv []string, timeout time.Duration) repoRunOutcome {
	outcome := repoRunOutcome{Test: name, Seed: seed}
	if timeout <= 0 || timeout > repoRunWallLimit {
		timeout = repoRunWallLimit
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, w.Binary, "-metatest")
	cmd.Dir = w.PackageDir
	stdin, err := cmd.StdinPipe()
	if err != nil {
		outcome.WorkerLost = true
		outcome.ProcessError = err.Error()
		return outcome
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		outcome.WorkerLost = true
		outcome.ProcessError = err.Error()
		return outcome
	}
	var diagnostics limitedTestLog
	cmd.Stderr = &diagnostics
	if err := cmd.Start(); err != nil {
		stdin.Close()
		outcome.WorkerLost = true
		outcome.ProcessError = err.Error()
		return outcome
	}
	encoder, decoder := json.NewEncoder(stdin), json.NewDecoder(stdout)
	finish := func() {
		_ = stdin.Close()
		_ = stdout.Close()
		waitErr := cmd.Wait()
		if waitErr != nil && outcome.ProcessError == "" && !outcome.TimedOut {
			outcome.ProcessError = waitErr.Error()
		}
		if runCtx.Err() != nil {
			outcome.TimedOut = true
		}
		outcome.Stderr = diagnostics.String()
	}
	var hello metatestHandshake
	if err := decoder.Decode(&hello); err != nil {
		outcome.WorkerLost = true
		outcome.ProcessError = fmt.Sprintf("handshake: %v", err)
		finish()
		return outcome
	}
	if hello.Protocol != 3 || hello.IdentityDigest != w.Digest || hello.Toolchain != w.Identity.Toolchain {
		outcome.WorkerLost = true
		outcome.ProcessError = fmt.Sprintf("handshake identity mismatch: %+v", hello)
		finish()
		return outcome
	}
	if err := encoder.Encode(hello); err != nil {
		outcome.WorkerLost = true
		outcome.ProcessError = fmt.Sprintf("handshake reply: %v", err)
		finish()
		return outcome
	}
	if err := encoder.Encode(&metatestRunConfig{Test: name, Seed: seed, ExtraEnv: extraEnv}); err != nil {
		outcome.WorkerLost = true
		outcome.ProcessError = fmt.Sprintf("run request: %v", err)
		finish()
		return outcome
	}
	var result metatestRunResult
	if err := decoder.Decode(&result); err != nil {
		outcome.WorkerLost = true
		outcome.ProcessError = fmt.Sprintf("run result: %v", err)
		finish()
		return outcome
	}
	outcome.Failed = result.Failed
	outcome.Err = result.Err
	outcome.Log = append([]byte(nil), result.LogOutput...)
	outcome.BuildDigest = result.BuildDigest
	outcome.ReplayRevision = result.ReplayRevision
	finish()
	if outcome.BuildDigest != w.Digest || outcome.ReplayRevision == "" {
		outcome.WorkerLost = true
		outcome.ProcessError = "result identity mismatch"
	}
	return outcome
}

// repoFrame finds the marked harness response in worker or test output.
func repoFrame(output []byte) (RepoWorkerResponse, error) {
	var found string
	for _, line := range bytes.Split(output, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if bytes.HasPrefix(line, []byte(repoResponseMarker)) {
			if found != "" {
				return RepoWorkerResponse{}, errors.New("multiple repository response frames")
			}
			found = strings.TrimSpace(string(bytes.TrimPrefix(line, []byte(repoResponseMarker))))
			continue
		}
		var entry struct {
			Message string `json:"msg"`
		}
		if json.Unmarshal(line, &entry) != nil || !strings.HasPrefix(entry.Message, repoResponseMarker) {
			continue
		}
		if found != "" {
			return RepoWorkerResponse{}, errors.New("multiple repository response frames")
		}
		found = strings.TrimSpace(strings.TrimPrefix(entry.Message, repoResponseMarker))
	}
	if found == "" {
		return RepoWorkerResponse{}, errors.New("missing repository response frame")
	}
	data, err := base64.RawStdEncoding.DecodeString(found)
	if err != nil {
		return RepoWorkerResponse{}, fmt.Errorf("malformed repository response frame: %w", err)
	}
	var response RepoWorkerResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return response, fmt.Errorf("decode repository response: %w", err)
	}
	if response.Version != repoWorkerProtocol {
		return response, fmt.Errorf("unsupported repository response version %d", response.Version)
	}
	return response, nil
}

func repoRequestEnv(request RepoWorkerRequest) ([]string, error) {
	if request.Version == 0 {
		request.Version = repoWorkerProtocol
	}
	data, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	if len(data) > testprotocol.MaxWorkloadRequestBytes*4 {
		return nil, fmt.Errorf("repository request exceeds its bound")
	}
	return []string{repoTaskEnv + "=" + base64.RawStdEncoding.EncodeToString(data)}, nil
}
