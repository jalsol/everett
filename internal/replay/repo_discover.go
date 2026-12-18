//go:build !sim

package replay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type repoListPackage struct {
	Dir          string
	ImportPath   string
	Module       *struct{ Path, Dir, GoMod string }
	TestGoFiles  []string
	XTestGoFiles []string
	Error        *struct{ Err string }
}

func decodeRepoList(reader io.Reader) ([]repoListPackage, error) {
	decoder := json.NewDecoder(reader)
	var listed []repoListPackage
	for {
		var pkg repoListPackage
		err := decoder.Decode(&pkg)
		if errors.Is(err, io.EOF) {
			return listed, nil
		}
		if err != nil {
			return listed, err
		}
		listed = append(listed, pkg)
	}
}

func repoWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func repoImports(file *ast.File) map[string]string {
	imports := make(map[string]string)
	for _, spec := range file.Imports {
		value, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		alias := value
		if index := strings.LastIndex(alias, "/"); index >= 0 {
			alias = alias[index+1:]
		}
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		if alias == "_" {
			continue
		}
		imports[alias] = value
	}
	return imports
}

func repoIsTestingT(expr ast.Expr, imports map[string]string) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	if ident, ok := star.X.(*ast.Ident); ok {
		return ident.Name == "T" && imports["."] == "testing"
	}
	selector, ok := star.X.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "T" {
		return false
	}
	ident, ok := selector.X.(*ast.Ident)
	return ok && imports[ident.Name] == "testing"
}

type testSuite struct {
	module string
	dirs   map[string]string
	tests  []ProjectTest
}

func discoverTests(ctx context.Context, pattern, name string) (testSuite, error) {
	suite := testSuite{dirs: map[string]string{}}
	cmd := newCommand(ctx, "go", "list", "-mod=readonly", "-e", "-json", "--", pattern)
	cmd.Env = repoEnvironment()
	var diagnostics limitedTestLog
	cmd.Stderr = &diagnostics
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return suite, err
	}
	if err = cmd.Start(); err != nil {
		return suite, err
	}
	packages, err := decodeRepoList(pipe)
	pipe.Close()
	waitErr := cmd.Wait()
	if err != nil {
		return suite, err
	}
	if waitErr != nil {
		message := diagnostics.String()
		if strings.Contains(message, "requires go >=") {
			message += "\nGoSim v0.9.2 supports Go 1.25 and 1.26 only."
		}
		return suite, fmt.Errorf("list packages: %w: %s", waitErr, message)
	}
	for _, pkg := range packages {
		if pkg.Module == nil || pkg.Dir == "" {
			if pkg.Error != nil {
				return suite, errors.New(pkg.Error.Err)
			}
			continue
		}
		if suite.module == "" {
			suite.module = pkg.Module.Dir
		}
		if suite.module != pkg.Module.Dir || !repoWithin(suite.module, pkg.Dir) {
			return suite, errors.New("select packages in one module")
		}
		suite.dirs[pkg.ImportPath] = mustRel(suite.module, pkg.Dir)
		for _, file := range append(pkg.TestGoFiles, pkg.XTestGoFiles...) {
			src, err := parser.ParseFile(token.NewFileSet(), filepath.Join(pkg.Dir, file), nil, parser.SkipObjectResolution)
			if err != nil {
				return suite, err
			}
			imports := repoImports(src)
			for _, decl := range src.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || fn.Type.Results != nil || fn.Type.TypeParams != nil || fn.Type.Params.NumFields() != 1 || !repoIsTestingT(fn.Type.Params.List[0].Type, imports) {
					continue
				}
				n := fn.Name.Name
				rest, ok := strings.CutPrefix(n, "Test")
				first, _ := utf8.DecodeRuneInString(rest)
				if !ok || unicode.IsLower(first) || name != "" && name != n {
					continue
				}
				suite.tests = append(suite.tests, ProjectTest{Package: pkg.ImportPath, Name: n})
			}
		}
	}
	slices.SortFunc(suite.tests, func(a, b ProjectTest) int {
		if a.Package != b.Package {
			return strings.Compare(a.Package, b.Package)
		}
		return strings.Compare(a.Name, b.Name)
	})
	suite.tests = slices.Compact(suite.tests)
	return suite, nil
}
