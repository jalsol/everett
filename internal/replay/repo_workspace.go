//go:build !sim

package replay

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"golang.org/x/mod/modfile"
)

const (
	repoGoToolchain  = "go1.26.9"
	repoGoDirective  = "1.26.0"
	gosimVersion     = "v0.9.2"
	repoFindingsName = "everett-"
)

//go:embed repo_gosum.txt
var repoGoSum string

type repoWorkspace struct {
	Root           string
	OriginalDir    string
	ModulePath     string
	Pattern        string
	WorkDir        string
	Output         string
	SourceDigest   string
	HarnessDigest  string
	HarnessDigests map[string]string
	Features       []string
	Targets        []RepoTarget
	Packages       map[string]RepoPackage
}

var repoSkipDirectories = map[string]bool{
	".git": true, ".hg": true, ".svn": true, ".gosim": true,
}

func prepareRepoWorkspace(ctx context.Context, inventory RepoInventory, targets []RepoTarget, output string) (*repoWorkspace, error) {
	if inventory.ModuleDir == "" || inventory.ModulePath == "" {
		return nil, errors.New("repository discovery did not identify a Go module")
	}
	root, err := os.MkdirTemp("", "everett-repo-")
	if err != nil {
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(root)
		}
	}()
	workspace := &repoWorkspace{
		Root: root, OriginalDir: inventory.ModuleDir, ModulePath: inventory.ModulePath,
		Pattern: inventory.Pattern,
		WorkDir: inventory.WorkDir,
		Targets: targets, Packages: make(map[string]RepoPackage),
		HarnessDigests: make(map[string]string),
	}
	for _, pkg := range inventory.Packages {
		workspace.Packages[pkg.ImportPath] = pkg
	}
	outputAbs, _ := filepath.Abs(output)
	workspace.Output = outputAbs
	digest, err := repoSourceDigest(inventory.ModuleDir, outputAbs)
	if err != nil {
		return nil, err
	}
	workspace.SourceDigest = digest
	if err := repoCopyTree(inventory.ModuleDir, root, outputAbs); err != nil {
		return nil, err
	}
	if err := repoRewriteModule(ctx, root); err != nil {
		return nil, err
	}
	packagesWithTargets := make(map[string][]RepoTarget)
	appPackages := make(map[string]bool)
	routePackages := make(map[string]bool)
	for _, target := range targets {
		packagesWithTargets[target.Package] = append(packagesWithTargets[target.Package], target)
		if target.Origin == RepoApplication {
			appPackages[target.Package] = true
			for _, route := range target.Routes {
				packagePath := route.Package
				if packagePath == "" {
					packagePath = target.Package
				}
				if packagePath != target.Package {
					routePackages[packagePath] = true
				}
			}
		}
	}
	packageSet := make(map[string]bool, len(packagesWithTargets)+len(routePackages))
	for packagePath := range packagesWithTargets {
		packageSet[packagePath] = true
	}
	for packagePath := range routePackages {
		packageSet[packagePath] = true
	}
	packagePaths := make([]string, 0, len(packageSet))
	for packagePath := range packageSet {
		packagePaths = append(packagePaths, packagePath)
	}
	sort.Strings(packagePaths)
	hasApp := len(appPackages) > 0
	runtimeImport := ""
	if hasApp || len(routePackages) > 0 {
		runtimeImport = inventory.ModulePath + "/internal/everettrepo"
		if err := writeRepoFile(filepath.Join(root, "internal", "everettrepo", "everett_repo.go"), []byte(repoRuntime())); err != nil {
			return nil, err
		}
	}
	for _, packagePath := range packagePaths {
		pkg, exists := workspace.Packages[packagePath]
		if !exists {
			return nil, fmt.Errorf("target package %s was not in the discovered inventory", packagePath)
		}
		packageDir := filepath.Join(root, mustRel(inventory.ModuleDir, pkg.Dir))
		if !repoWithin(root, packageDir) {
			return nil, fmt.Errorf("package %s escapes the module root", packagePath)
		}
		var components []RepoTarget
		for _, target := range packagesWithTargets[packagePath] {
			if target.Origin == RepoComponent {
				components = append(components, target)
			}
		}
		if appPackages[packagePath] {
			if err := instrumentRepoPackage(packageDir, pkg, false); err != nil {
				return nil, fmt.Errorf("instrument package %s: %w", packagePath, err)
			}
			if err := writeRepoFile(filepath.Join(packageDir, "everett_repo_instrument.go"), []byte(repoAppInstrumentation(pkg.Name, runtimeImport))); err != nil {
				return nil, err
			}
			if err := writeRepoFile(filepath.Join(packageDir, "everett_repo_harness_test.go"), []byte(repoAppHarness(pkg.Name, packagePath, components))); err != nil {
				return nil, err
			}
			continue
		}
		if routePackages[packagePath] {
			if err := instrumentRepoPackage(packageDir, pkg, true); err != nil {
				return nil, fmt.Errorf("instrument package %s: %w", packagePath, err)
			}
			if err := writeRepoFile(filepath.Join(packageDir, "everett_repo_instrument.go"), []byte(repoRouteInstrumentation(pkg.Name, runtimeImport))); err != nil {
				return nil, err
			}
		}
		if len(components) > 0 {
			if err := writeRepoFile(filepath.Join(packageDir, "everett_repo_harness_test.go"), []byte(repoComponentHarness(pkg.Name, packagePath, components))); err != nil {
				return nil, err
			}
		}
	}
	features, err := repoFeatures(filepath.Join(inventory.ModuleDir, "gosim.json"), hasApp)
	if err != nil {
		return nil, err
	}
	workspace.Features = features
	config, _ := json.Marshal(struct {
		Schema       int      `json:"schema"`
		Features     []string `json:"features"`
		SimulationOS string   `json:"simulation_os"`
	}{Schema: 2, Features: features, SimulationOS: "linux"})
	config = append(config, '\n')
	if err := os.WriteFile(filepath.Join(root, "gosim.json"), config, 0o644); err != nil {
		return nil, err
	}
	if err := repoAppendGoSum(filepath.Join(root, "go.sum")); err != nil {
		return nil, err
	}
	if err := repoRunTidy(ctx, root); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Keep target dependency diagnostics for the per-package build instead of
		// rejecting the whole module when one package cannot resolve its imports.
	}
	if err := repoRewriteModule(ctx, root); err != nil {
		return nil, err
	}
	if err := repoAppendGoSum(filepath.Join(root, "go.sum")); err != nil {
		return nil, err
	}
	for packagePath, packageTargets := range packagesWithTargets {
		digest, err := repoHarnessDigest(packageTargets, workspace.Packages[packagePath], root)
		if err != nil {
			return nil, err
		}
		workspace.HarnessDigests[packagePath] = digest
	}
	harnessPackages := make([]string, 0, len(workspace.HarnessDigests))
	for packagePath := range workspace.HarnessDigests {
		harnessPackages = append(harnessPackages, packagePath)
	}
	sort.Strings(harnessPackages)
	if len(harnessPackages) > 0 {
		workspace.HarnessDigest = workspace.HarnessDigests[harnessPackages[0]]
	}
	cleanup = false
	return workspace, nil
}

func (w *repoWorkspace) close() {
	if w != nil && w.Root != "" {
		_ = os.RemoveAll(w.Root)
	}
}

func mustRel(base, path string) string {
	rel, err := filepath.Rel(base, path)
	if err != nil {
		return filepath.Base(path)
	}
	return rel
}

func repoCopyTree(source, destination, output string) error {
	source, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	output, _ = filepath.Abs(output)
	links := make(map[string]string)
	err = filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == source {
			return nil
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if repoSkipDirectories[entry.Name()] || (output != "" && path == output) {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(destination, rel), 0o755)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil {
				return fmt.Errorf("resolve symlink %s: %w", rel, err)
			}
			if !repoWithin(source, resolved) {
				return fmt.Errorf("symlink %s escapes the module root", rel)
			}
			links[rel] = resolved
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		destinationPath := filepath.Join(destination, rel)
		if err := os.MkdirAll(filepath.Dir(destinationPath), 0o755); err != nil {
			return err
		}
		return repoCopyFile(path, destinationPath, info.Mode().Perm())
	})
	if err != nil {
		return err
	}
	for rel, resolved := range links {
		destinationPath := filepath.Join(destination, rel)
		target := filepath.Join(destination, mustRel(source, resolved))
		linkTarget, err := filepath.Rel(filepath.Dir(destinationPath), target)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(destinationPath), 0o755); err != nil {
			return err
		}
		if err := os.Symlink(linkTarget, destinationPath); err != nil {
			return err
		}
	}
	return nil
}

func repoCopyFile(source, destination string, mode fs.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}

func writeRepoFile(path string, data []byte) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("generated file %s already exists in the module copy", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func repoRewriteModule(ctx context.Context, root string) error {
	path := filepath.Join(root, "go.mod")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read module go.mod: %w", err)
	}
	file, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return fmt.Errorf("parse module go.mod: %w", err)
	}
	if file.Module == nil {
		return errors.New("module go.mod has no module path")
	}
	for _, replace := range file.Replace {
		if replace.New.Version == "" {
			return fmt.Errorf("unsupported local replacement %s => %s in go.mod", replace.Old.Path, replace.New.Path)
		}
	}
	file.DropGoStmt()
	if err := file.AddGoStmt(repoGoDirective); err != nil {
		return err
	}
	file.DropToolchainStmt()
	if err := file.DropRequire(gosimModulePath); err != nil {
		return err
	}
	if err := file.AddRequire(gosimModulePath, gosimVersion); err != nil {
		return err
	}
	for _, required := range repoIndirectRequirements {
		exists := false
		for _, entry := range file.Require {
			if entry.Mod.Path == required.path {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		if err := file.AddRequire(required.path, required.version); err != nil {
			return err
		}
	}
	if err := file.DropTool(gosimToolPath); err != nil {
		return err
	}
	if err := file.AddTool(gosimToolPath); err != nil {
		return err
	}
	formatted, err := file.Format()
	if err != nil {
		return err
	}
	return os.WriteFile(path, formatted, 0o644)
}

var repoIndirectRequirements = []struct{ path, version string }{
	{"github.com/dave/dst", "v0.27.3"},
	{"github.com/google/go-cmp", "v0.6.0"},
	{"github.com/mattn/go-isatty", "v0.0.20"},
	{"github.com/mattn/go-sqlite3", "v1.14.24"},
	{"golang.org/x/mod", "v0.22.0"},
	{"golang.org/x/sync", "v0.9.0"},
	{"golang.org/x/sys", "v0.27.0"},
	{"golang.org/x/tools", "v0.27.0"},
	{"mvdan.cc/gofumpt", "v0.7.0"},
}

func repoAppendGoSum(path string) error {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lines := make(map[string]bool)
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) != "" {
			lines[line] = true
		}
	}
	for _, line := range strings.Split(repoGoSum, "\n") {
		if strings.TrimSpace(line) != "" {
			lines[line] = true
		}
	}
	merged := make([]string, 0, len(lines))
	for line := range lines {
		merged = append(merged, line)
	}
	sort.Strings(merged)
	return os.WriteFile(path, []byte(strings.Join(merged, "\n")+"\n"), 0o644)
}

func repoFeatures(path string, application bool) ([]string, error) {
	features := map[string]bool{"rt": true}
	if application {
		features["net"] = true
	}
	data, err := os.ReadFile(path)
	if err == nil {
		var wire struct {
			Features []string `json:"features"`
		}
		if json.Unmarshal(data, &wire) == nil {
			for _, feature := range wire.Features {
				if feature == "rt" || feature == "fs" || feature == "net" {
					features[feature] = true
				}
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	order := []string{"rt", "fs", "net"}
	result := make([]string, 0, len(features))
	for _, feature := range order {
		if features[feature] {
			result = append(result, feature)
		}
	}
	return result, nil
}

func repoRunTidy(ctx context.Context, root string) error {
	command := newCommand(ctx, "go", "mod", "tidy", "-e")
	command.Dir = root
	command.Env = repoEnvironment()
	var output limitedTestLog
	command.Stdout, command.Stderr = &output, &output
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("prepare module copy: go mod tidy: %w: %s", err, strings.TrimSpace(output.String()))
	}
	return nil
}

func repoEnvironment() []string {
	env := os.Environ()
	env = repoSetEnv(env, "GOTOOLCHAIN", repoGoToolchain)
	env = repoSetEnv(env, "GOWORK", "off")
	return env
}

func repoSetEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := env[:0]
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return append(out, prefix+value)
}

func (w *repoWorkspace) harnessDigestFor(packagePath string) string {
	if digest, ok := w.HarnessDigests[packagePath]; ok {
		return digest
	}
	return w.HarnessDigest
}

func repoHarnessDigest(targets []RepoTarget, record RepoPackage, root string) (string, error) {
	hash := sha256.New()
	_, _ = io.WriteString(hash, repoGeneratorVersion+"\n")
	_, _ = io.WriteString(hash, record.ImportPath+"\n")
	relative, err := filepath.Rel(record.ModuleDir, record.Dir)
	if err != nil {
		relative = filepath.Base(record.Dir)
	}
	copiedDir := filepath.Join(root, relative)
	for _, name := range []string{"everett_repo_instrument.go", "everett_repo_harness_test.go"} {
		data, err := os.ReadFile(filepath.Join(copiedDir, name))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return "", err
		}
		_, _ = io.WriteString(hash, name+"\n")
		_, _ = hash.Write(data)
		_, _ = io.WriteString(hash, "\n")
	}
	sorted := append([]RepoTarget(nil), targets...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	data, err := json.Marshal(sorted)
	if err != nil {
		return "", err
	}
	_, _ = hash.Write(data)
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func repoSourceDigest(moduleDir string, excludes ...string) (string, error) {
	moduleDir, err := filepath.Abs(moduleDir)
	if err != nil {
		return "", err
	}
	excluded := make(map[string]bool)
	for _, exclude := range excludes {
		if exclude != "" {
			excluded[exclude] = true
		}
	}
	hash := sha256.New()
	type pair struct{ path, value string }
	var entries []pair
	err = filepath.WalkDir(moduleDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == moduleDir {
			return nil
		}
		rel, err := filepath.Rel(moduleDir, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if repoSkipDirectories[entry.Name()] || excluded[path] {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			entries = append(entries, pair{rel, "link:" + target})
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		entries = append(entries, pair{rel, hex.EncodeToString(sum[:])})
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
	for _, entry := range entries {
		_, _ = io.WriteString(hash, entry.path+"\x00"+entry.value+"\n")
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func repoFeatureContains(features []string, want string) bool {
	return slices.Contains(features, want)
}
