//go:build !sim

package replay

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

const (
	gosimToolPath   = "github.com/neria-cloud/gosim/cmd/gosim"
	gosimModulePath = "github.com/neria-cloud/gosim"
	maxLogBytes     = 512 * 1024
)

type limitedTestLog struct{ strings.Builder }

func (log *limitedTestLog) Write(p []byte) (int, error) {
	limit := min(len(p), max(0, maxLogBytes-log.Len()))
	log.Builder.Write(p[:limit])
	return len(p), nil
}

// gosimIdentity mirrors the canonical identity emitted by GoSim's lookup-test.
type gosimIdentity struct {
	Schema            int             `json:"schema"`
	Toolchain         string          `json:"toolchain"`
	ToolchainDigest   string          `json:"toolchain_digest"`
	StdlibDigest      string          `json:"stdlib_digest"`
	Profile           string          `json:"profile"`
	AdapterRevision   string          `json:"adapter_revision"`
	ContractDigest    string          `json:"contract_digest"`
	RuntimeRevision   string          `json:"runtime_revision"`
	ProviderRevisions []gosimRevision `json:"provider_revisions"`
	HostOS            string          `json:"host_os"`
	HostArch          string          `json:"host_arch"`
	SimulationOS      string          `json:"simulation_os"`
	SimulationArch    string          `json:"simulation_arch"`
	Features          []string        `json:"features"`
	Race              bool            `json:"race"`
	Experiments       string          `json:"experiments"`
	Tags              []string        `json:"tags"`
	ModuleGraphDigest string          `json:"module_graph_digest"`
	TranslatorDigest  string          `json:"translator_digest"`
	DebugPolicyDigest string          `json:"debug_policy_digest"`
}

type gosimRevision struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

func (id gosimIdentity) digest() (string, error) {
	if id.Tags == nil {
		id.Tags = []string{}
	}
	if id.ProviderRevisions == nil {
		id.ProviderRevisions = []gosimRevision{}
	}
	data, err := json.Marshal(id)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

type programWorker struct {
	dependencies []CrashDependency
	Target       ProjectTest
	gosimWorker
}

type gosimWorker struct {
	PackageDir   string
	Binary       string
	Identity     gosimIdentity
	Digest       string
	SourceDigest string
}

// resolve builds only on a cache miss. A nil environment inherits the caller's.
func (w *gosimWorker) resolve(ctx context.Context, pkg, dir string, env []string) error {
	err := w.lookup(ctx, pkg, dir, env)
	if err == nil || !isGosimCacheMiss(err) {
		return err
	}
	build := newCommand(ctx, "go", "tool", "gosim", "build-tests", pkg)
	build.Dir, build.Env = dir, env
	var output limitedTestLog
	build.Stdout, build.Stderr = &output, &output
	if err := build.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("build GoSim worker for %s: %w: %s", pkg, err, strings.TrimSpace(output.String()))
	}
	return w.lookup(ctx, pkg, dir, env)
}

func (w *gosimWorker) lookup(ctx context.Context, pkg, dir string, env []string) error {
	lookup := newCommand(ctx, "go", "tool", "gosim", "lookup-test", pkg)
	lookup.Dir, lookup.Env = dir, env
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
		return fmt.Errorf("look up GoSim worker for %s: %w: %s", pkg, err, message)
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
		return fmt.Errorf("GoSim worker lookup for %s returned an incomplete identity", pkg)
	}
	digest, err := result.Identity.digest()
	if err != nil {
		return err
	}
	// GoSim's handshake digest identifies the runtime configuration. Also
	// bind exact replay to the selected sources, independent of the temporary root.
	normalized := make(map[string]string, len(result.Sources))
	for path, value := range result.Sources {
		if repoWithin(dir, path) && !repoWithin(filepath.Join(dir, ".gosim"), path) {
			normalized[filepath.ToSlash(mustRel(dir, path))] = value
		}
	}
	if len(normalized) == 0 {
		return fmt.Errorf("GoSim returned no source identity for %s", pkg)
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(data)
	w.SourceDigest = hex.EncodeToString(hash[:])
	w.Binary, w.Identity, w.Digest = result.Binary, result.Identity, digest
	return nil
}

func isGosimCacheMiss(err error) bool {
	message := err.Error()
	return strings.Contains(message, " unavailable for the selected identity and current sources:") ||
		strings.Contains(message, "gosim: verify prebuilt ")
}
