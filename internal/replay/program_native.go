//go:build !sim

package replay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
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
	Target ProjectTest
	gosimWorker
}

type gosimWorker struct {
	PackageDir string
	Binary     string
	Identity   gosimIdentity
	Digest     string
}

// prepareProgramWorker validates a module's GoSim opt-in and resolves its test worker.
func prepareProgramWorker(ctx context.Context, target ProjectTest) (*programWorker, error) {
	if !strings.HasPrefix(target.Name, "Test") || strings.Contains(target.Name, "/") {
		return nil, fmt.Errorf("select one top-level Go test, for example --test TestOrder")
	}
	if target.Package == "" {
		target.Package = "."
	}
	list := newCommand(ctx, "go", "list", "-json", "--", target.Package)
	var listErrors limitedTestLog
	list.Stderr = &listErrors
	data, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("resolve test package %q: %w: %s", target.Package, err, strings.TrimSpace(listErrors.String()))
	}
	var pkg struct {
		Dir        string
		ImportPath string
		Module     *struct{ Dir, Path string }
	}
	if err := json.Unmarshal(data, &pkg); err != nil || pkg.Dir == "" || pkg.ImportPath == "" {
		return nil, fmt.Errorf("--package must resolve to exactly one Go package")
	}
	if pkg.Module == nil || pkg.Module.Dir == "" || pkg.Module.Path == "" {
		return nil, fmt.Errorf("package %s is not inside a Go module; run everett fuzz from the workload module", pkg.ImportPath)
	}
	if err := validateModuleOptIn(pkg.Module.Dir); err != nil {
		return nil, err
	}
	if err := findTestFunction(pkg.Dir, target.Name); err != nil {
		return nil, fmt.Errorf("test %s in package %s: %w", target.Name, pkg.ImportPath, err)
	}
	target.Package = pkg.ImportPath
	worker := &programWorker{Target: target}
	worker.PackageDir = pkg.Dir
	if err := worker.resolve(ctx, target.Package, pkg.Module.Dir, nil); err != nil {
		return nil, err
	}
	return worker, nil
}

func validateModuleOptIn(moduleDir string) error {
	data, err := os.ReadFile(filepath.Join(moduleDir, "go.mod"))
	if err != nil {
		return fmt.Errorf("read module go.mod: %w", err)
	}
	file, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return fmt.Errorf("parse module go.mod: %w", err)
	}
	hasTool := slices.ContainsFunc(file.Tool, func(tool *modfile.Tool) bool {
		return tool.Path == gosimToolPath
	})
	if !hasTool {
		return fmt.Errorf("module %s must declare `tool %s` in go.mod; run `go get -tool %s@v0.9.2`", file.Module.Mod.Path, gosimToolPath, gosimToolPath)
	}
	hasRequire := slices.ContainsFunc(file.Require, func(required *modfile.Require) bool {
		return required.Mod.Path == gosimModulePath
	})
	if !hasRequire {
		return fmt.Errorf("module %s must require %s; run `go get %s@v0.9.2`", file.Module.Mod.Path, gosimModulePath, gosimModulePath)
	}
	config, err := os.ReadFile(filepath.Join(moduleDir, "gosim.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("module %s needs gosim.json with schema 2 and features [\"rt\"]", file.Module.Mod.Path)
		}
		return fmt.Errorf("read gosim.json: %w", err)
	}
	var wire struct {
		Schema       int      `json:"schema"`
		Features     []string `json:"features"`
		SimulationOS string   `json:"simulation_os"`
	}
	decoder := json.NewDecoder(bytes.NewReader(config))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&wire); err != nil {
		return fmt.Errorf("decode gosim.json: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("gosim.json must contain exactly one JSON object")
	}
	if wire.Schema != 2 {
		return fmt.Errorf("gosim.json schema must be 2")
	}
	if len(wire.Features) == 0 || !slices.Contains(wire.Features, "rt") {
		return fmt.Errorf("gosim.json features must include \"rt\"")
	}
	for _, feature := range wire.Features {
		if feature != "rt" && feature != "fs" && feature != "net" {
			return fmt.Errorf("gosim.json has unknown feature %q", feature)
		}
	}
	if wire.SimulationOS != "" && wire.SimulationOS != "linux" {
		return fmt.Errorf("gosim.json simulation_os must be linux, got %q", wire.SimulationOS)
	}
	return nil
}

func findTestFunction(packageDir, name string) error {
	entries, err := os.ReadDir(packageDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(packageDir, entry.Name()), nil, 0)
		if err != nil {
			return err
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if ok && function.Recv == nil && function.Name.Name == name {
				return nil
			}
		}
	}
	return fmt.Errorf("%q was not found; add a top-level test or check --test", name)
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
	w.Binary, w.Identity, w.Digest = result.Binary, result.Identity, digest
	return nil
}

func isGosimCacheMiss(err error) bool {
	message := err.Error()
	return strings.Contains(message, " unavailable for the selected identity and current sources:") ||
		strings.Contains(message, "gosim: verify prebuilt ")
}
