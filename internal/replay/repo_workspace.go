//go:build !sim

package replay

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

const (
	repoGoToolchain = "go1.26.12"
	repoGoDirective = "1.26.0"
	gosimVersion    = "v0.9.2"
)

//go:embed repo_gosum.txt
var repoGoSum string

type repoWorkspace struct {
	original     string
	dependencies []CrashDependency
	Root         string
	Env          []string
}

var repoSkipDirectories = map[string]bool{
	".git": true, ".hg": true, ".svn": true, ".gosim": true,
}

func prepareRepoWorkspace(ctx context.Context, moduleDir, output string) (*repoWorkspace, error) {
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
	workspace := &repoWorkspace{Root: root, original: moduleDir}
	if err := repoCopyTree(moduleDir, root, output); err != nil {
		return nil, err
	}
	if err := repoRewriteModule(moduleDir, root); err != nil {
		return nil, err
	}
	features, err := repoFeatures(filepath.Join(moduleDir, "gosim.json"))
	if err != nil {
		return nil, err
	}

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
	if err := repoRewriteModule(moduleDir, root); err != nil {
		return nil, err
	}
	if err := repoAppendGoSum(filepath.Join(root, "go.sum")); err != nil {
		return nil, err
	}
	// Prefer the GoSim-compatible patch release when the module allows it.
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	mod, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return nil, err
	}
	workspace.Env = repoEnvironment()
	if version.Compare("go"+mod.Go.Version, "go1.26.9") <= 0 {
		workspace.Env = repoSetEnv(workspace.Env, "GOTOOLCHAIN", "go1.26.9")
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
			// Module rewriting makes the copied go.mod disagree with vendor/modules.txt.
			// The module cache supplies dependencies instead.
			if repoSkipDirectories[entry.Name()] || (output != "" && path == output) ||
				path == filepath.Join(source, "vendor") {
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

func repoRewriteModule(original, root string) error {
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
		if replace.New.Version == "" && !filepath.IsAbs(replace.New.Path) {
			if err := file.AddReplace(replace.Old.Path, replace.Old.Version, filepath.Clean(filepath.Join(original, replace.New.Path)), ""); err != nil {
				return err
			}
		}
	}
	if file.Go == nil || version.Compare("go"+file.Go.Version, "go"+repoGoDirective) < 0 {
		if err := file.AddGoStmt(repoGoDirective); err != nil {
			return err
		}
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
	merged := sortedKeys(lines)
	return os.WriteFile(path, []byte(strings.Join(merged, "\n")+"\n"), 0o644)
}

func repoFeatures(path string) ([]string, error) {
	features := map[string]bool{"rt": true}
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
