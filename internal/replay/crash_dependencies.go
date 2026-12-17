//go:build !sim

package replay

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/tools/go/packages"
)

const everettModule = "github.com/jalsol/everett"

func ParseCrashDeps(value string) ([]string, error) {
	paths := strings.Split(value, ",")
	for i, p := range paths {
		p = strings.TrimSpace(p)
		if err := module.CheckImportPath(p); err != nil || reservedModule(p) {
			return nil, fmt.Errorf("--crash-deps: invalid or reserved module %q", p)
		}
		paths[i] = p
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}

func reservedModule(path string) bool {
	return path == everettModule || path == gosimModulePath
}

func depRoot(root, path string) string {
	return filepath.Join(root, ".everett-deps", fmt.Sprintf("%x", sha256.Sum256([]byte(path))))
}

// Resolve through unselected packages before changing the prepared module graph.
func (w *repoWorkspace) prepareDependencies(ctx context.Context, target string, paths []string) error {
	pkgs, err := packages.Load(&packages.Config{Context: ctx, Dir: w.Root, Env: w.Env, Tests: true, Mode: packages.NeedName | packages.NeedImports | packages.NeedDeps | packages.NeedModule | packages.NeedFiles}, target)
	if err != nil {
		return err
	}
	modules := map[string]*packages.Module{}
	packages.Visit(pkgs, func(p *packages.Package) bool {
		if m := p.Module; m != nil && !m.Main {
			modules[m.Path] = m
		}
		return true
	}, nil)
	file := filepath.Join(w.Root, "go.mod")
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	mod, err := modfile.Parse(file, data, nil)
	if err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(w.Root, ".everett-deps"), 0755); err != nil {
		return fmt.Errorf("--crash-deps: %w", err)
	}
	for _, path := range paths {
		m := modules[path]
		if m == nil || reservedModule(path) || m.Dir == "" {
			return fmt.Errorf("--crash-deps: unavailable or reserved module %q in %s", path, target)
		}
		id := CrashDependency{Path: path, Version: m.Version}
		if r := m.Replace; r != nil {
			if reservedModule(r.Path) {
				return fmt.Errorf("--crash-deps: %s replaces reserved module %s", path, r.Path)
			}
			if r.Version != "" {
				id.Replacement = r.Path + "@" + r.Version
			} else {
				rel, err := filepath.Rel(w.original, m.Dir)
				if err != nil {
					return err
				}
				id.Replacement = filepath.ToSlash(rel)
			}
		}
		dst := depRoot(w.Root, path)
		if err := copyDependency(m.Dir, dst); err != nil {
			return fmt.Errorf("--crash-deps %s: %w", path, err)
		}
		// Remove any wildcard replacement so GoSim sees only the private source.
		if err := mod.DropReplace(path, ""); err != nil {
			return err
		}
		if err := mod.AddReplace(path, m.Version, "./"+filepath.ToSlash(mustRel(w.Root, dst)), ""); err != nil {
			return err
		}
		w.dependencies = append(w.dependencies, id)
	}
	data, err = mod.Format()
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0644)
}

func copyDependency(src, dst string) error {
	src, err := filepath.EvalSymlinks(src)
	if err != nil {
		return err
	}
	if repoWithin(src, dst) {
		return fmt.Errorf("recursive module copy from %s", src)
	}
	if err := os.Mkdir(dst, 0755); err != nil {
		return err
	}
	return repoCopyTree(src, dst, "")
}
