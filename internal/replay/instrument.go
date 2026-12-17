//go:build !sim

package replay

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ast/astutil"
	"golang.org/x/tools/go/packages"
)

const hookPath = "github.com/jalsol/everett/scenario/crashpoint"

func mutationName(info *types.Info, expr ast.Expr) string {
	var obj types.Object
	switch f := ast.Unparen(expr).(type) {
	case *ast.SelectorExpr:
		if sel := info.Selections[f]; sel != nil && sel.Kind() != types.MethodVal {
			return ""
		}
		obj = info.Uses[f.Sel]
	case *ast.Ident:
		obj = info.Uses[f]
	}
	fn, ok := obj.(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "os" {
		return ""
	}
	recv := fn.Signature().Recv()
	if recv == nil {
		switch fn.Name() {
		case "Rename", "Remove", "Mkdir", "Create", "WriteFile":
			return fn.Name()
		}
	} else if types.TypeString(recv.Type(), nil) == "*os.File" {
		switch fn.Name() {
		case "Write", "WriteAt", "WriteString", "Sync", "Truncate":
			return fn.Name()
		}
	}
	return ""
}

// Visit typed files in the main module and selected private copies.
// Test variants can share syntax trees, so plan all rewrites before publishing.
func (w *repoWorkspace) instrument(ctx context.Context, target string, paths ...string) error {
	roots := map[string]string{}
	if len(paths) > 0 {
		if err := w.prepareDependencies(ctx, target, paths); err != nil {
			return err
		}
		for _, path := range paths {
			roots[path] = depRoot(w.Root, path)
		}
	}
	loaded := map[string]bool{}
	pkgs, err := packages.Load(&packages.Config{Context: ctx, Dir: w.Root, Env: w.Env, Tests: true, Mode: packages.LoadAllSyntax | packages.NeedModule}, target)
	if err != nil {
		return err
	}
	type edit struct {
		root string
		data []byte
	}
	edits := map[string]edit{}
	seen := map[string]bool{}
	var failed error
	packages.Visit(pkgs, func(p *packages.Package) bool {
		if failed != nil || p.Module == nil {
			return false
		}
		root := w.Root
		prefix := ""
		if !p.Module.Main {
			var selected bool
			root, selected = roots[p.Module.Path]
			if !selected {
				return len(roots) > 0
			}
			if filepath.Clean(p.Module.Dir) != root {
				failed = fmt.Errorf("instrument %s: unexpected module root %s", p.Module.Path, p.Module.Dir)
				return false
			}
			loaded[p.Module.Path] = true
			prefix = p.Module.Path + "/"
		}
		if p.PkgPath == hookPath || strings.HasPrefix(p.PkgPath, hookPath+"/") {
			return false
		}
		if len(p.Errors) > 0 {
			failed = fmt.Errorf("instrument %s: %s", p.PkgPath, p.Errors[0])
			return false
		}
		for _, file := range p.Syntax {
			path := p.Fset.PositionFor(file.Pos(), false).Filename
			if !repoWithin(root, path) {
				if prefix != "" {
					failed = fmt.Errorf("instrument %s: source outside dependency copy: %s", p.Module.Path, path)
					return false
				}
				continue
			}
			if seen[path] {
				continue
			}
			seen[path] = true
			if p.PkgPath == "github.com/jalsol/everett/scenario" || strings.HasPrefix(p.PkgPath, "github.com/jalsol/everett/internal/") {
				continue
			}
			names := map[string]bool{}
			ast.Inspect(file, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					names[id.Name] = true
				}
				return true
			})
			alias := "everettCrashPoint"
			for names[alias] {
				alias += "_"
			}
			changed := false
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				name := mutationName(p.TypesInfo, call.Fun)
				if name == "" {
					return true
				}
				pos := p.Fset.PositionFor(call.Pos(), false)
				site := fmt.Sprintf("%s:%d:%d", prefix+filepath.ToSlash(mustRel(root, path)), pos.Line, pos.Column)
				call.Fun = &ast.CallExpr{
					Fun:  &ast.SelectorExpr{X: ast.NewIdent(alias), Sel: ast.NewIdent(name)},
					Args: []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(site)}, call.Fun},
				}
				changed = true
				return true
			})
			if !changed {
				continue
			}
			astutil.AddNamedImport(p.Fset, file, alias, hookPath)
			var buf bytes.Buffer
			if err := format.Node(&buf, p.Fset, file); err != nil {
				failed = err
				return false
			}
			edits[path] = edit{root, buf.Bytes()}
		}
		return true
	}, nil)
	if failed != nil {
		return failed
	}
	for _, path := range paths {
		if !loaded[path] {
			return fmt.Errorf("instrument %s: missing prepared dependency", path)
		}
	}
	if len(edits) == 0 {
		return fmt.Errorf("no supported filesystem mutation calls found in %s", target)
	}
	for path, change := range edits {
		real, err := filepath.EvalSymlinks(path)
		if err != nil || !repoWithin(change.root, real) {
			return fmt.Errorf("instrumentation outside prepared workspace: %s", path)
		}
		if err := os.Chmod(path, 0600); err != nil {
			return err
		}
		if err := os.WriteFile(path, change.data, 0600); err != nil {
			return err
		}
	}
	return nil
}
