//go:build !sim

package replay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

type repoListPackage struct {
	Dir          string
	ImportPath   string
	Name         string
	Module       *struct{ Path, Dir, GoMod string }
	GoFiles      []string
	CgoFiles     []string
	TestGoFiles  []string
	XTestGoFiles []string
	Error        *struct{ Err string }
	DepsErrors   []struct{ Err string }
	Incomplete   bool
	Standard     bool
	DepOnly      bool
}

type repoParsedFile struct {
	path        string
	rel         string
	packagePath string
	file        *ast.File
	imports     map[string]string
	fset        *token.FileSet
}

type repoTypeDecl struct {
	expr ast.Expr
}

type repoTypeResolver struct {
	decls map[string]repoTypeDecl
}

type repoDiscoveryPackage struct {
	pkg         RepoPackage
	sourceFiles []repoParsedFile
	queryKeys   []string
	bodyFields  []RepoField
	hasMain     bool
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

func repoReachablePackages(root string, packages map[string]*repoDiscoveryPackage) map[string]bool {
	reachable := map[string]bool{root: true}
	queue := []string{root}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		info := packages[current]
		if info == nil {
			continue
		}
		for _, file := range info.sourceFiles {
			for _, spec := range file.file.Imports {
				path, err := strconv.Unquote(spec.Path.Value)
				if err != nil || reachable[path] {
					continue
				}
				if _, ok := packages[path]; !ok {
					continue
				}
				reachable[path] = true
				queue = append(queue, path)
			}
		}
	}
	return reachable
}

// DiscoverRepository lists one module and classifies its runnable targets without
// executing any target code.
func DiscoverRepository(ctx context.Context, pattern string) (RepoInventory, error) {
	return discoverRepositoryIn(ctx, "", pattern)
}

func discoverRepositoryIn(ctx context.Context, dir, pattern string) (RepoInventory, error) {
	inventory := RepoInventory{Pattern: pattern}
	workDir := dir
	if workDir == "" {
		workDir, _ = os.Getwd()
	}
	inventory.WorkDir = workDir
	if strings.TrimSpace(pattern) == "" {
		return inventory, errors.New("discover requires a Go package pattern")
	}
	cmd := newCommand(ctx, "go", "list", "-e", "-deps", "-json=Dir,ImportPath,Name,Module,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,Error,DepsErrors,Incomplete,Standard,DepOnly", "-mod=readonly", "--", pattern)
	if dir != "" {
		cmd.Dir = dir
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return inventory, err
	}
	var stderr limitedTestLog
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return inventory, fmt.Errorf("resolve package pattern %q: %w", pattern, err)
	}
	listed, decodeErr := decodeRepoList(stdout)
	if decodeErr != nil {
		_, _ = io.Copy(io.Discard, stdout)
	}
	runErr := cmd.Wait()
	if ctx.Err() != nil {
		return inventory, ctx.Err()
	}
	if decodeErr != nil {
		return inventory, fmt.Errorf("decode package listing for %q: %w", pattern, decodeErr)
	}
	if len(listed) == 0 {
		if runErr != nil {
			message := strings.TrimSpace(stderr.String())
			if message == "" {
				message = runErr.Error()
			}
			return inventory, fmt.Errorf("resolve package pattern %q: %s", pattern, message)
		}
		return inventory, fmt.Errorf("package pattern %q matched no Go packages", pattern)
	}
	sort.Slice(listed, func(i, j int) bool { return listed[i].ImportPath < listed[j].ImportPath })
	var modulePath, moduleDir string
	for _, pkg := range listed {
		if pkg.DepOnly || pkg.Standard || pkg.Module == nil || pkg.Module.Dir == "" || pkg.Module.Path == "" {
			continue
		}
		if modulePath == "" {
			modulePath, moduleDir = pkg.Module.Path, pkg.Module.Dir
			break
		}
	}
	if modulePath == "" {
		return inventory, fmt.Errorf("package pattern %q matched no package inside a Go module", pattern)
	}
	moduleDir, err = filepath.Abs(moduleDir)
	if err != nil {
		return inventory, err
	}
	inventory.ModulePath, inventory.ModuleDir = modulePath, moduleDir
	seenGaps := make(map[string]bool)
	addGap := func(gap RepoGap) {
		if gap.Reason == "" {
			return
		}
		key := gap.Package + "\x00" + gap.Target + "\x00" + gap.Symbol + "\x00" + gap.Reason
		if seenGaps[key] {
			return
		}
		seenGaps[key] = true
		inventory.Gaps = append(inventory.Gaps, gap)
	}
	fset := token.NewFileSet()
	var listedPackages []repoDiscoveryPackage
	for _, pkg := range listed {
		if pkg.Standard || pkg.Module == nil || (pkg.DepOnly && pkg.Module.Path != modulePath) {
			continue
		}
		if pkg.Module.Path != modulePath || pkg.ImportPath == "" || pkg.Dir == "" {
			addGap(RepoGap{Package: pkg.ImportPath, Reason: fmt.Sprintf("package is outside module %s", modulePath)})
			continue
		}
		dir, err := filepath.Abs(pkg.Dir)
		if err != nil {
			addGap(RepoGap{Package: pkg.ImportPath, Reason: err.Error()})
			continue
		}
		if !repoWithin(moduleDir, dir) {
			addGap(RepoGap{Package: pkg.ImportPath, Reason: "package directory escapes the module root"})
			continue
		}
		record := RepoPackage{
			ImportPath: pkg.ImportPath, Dir: dir, Name: pkg.Name,
			ModulePath: pkg.Module.Path, ModuleDir: pkg.Module.Dir,
			GoFiles:      append([]string(nil), pkg.GoFiles...),
			TestGoFiles:  append([]string(nil), pkg.TestGoFiles...),
			XTestGoFiles: append([]string(nil), pkg.XTestGoFiles...),
		}
		if pkg.Error != nil && pkg.Error.Err != "" {
			record.Errors = append(record.Errors, pkg.Error.Err)
			addGap(RepoGap{Package: pkg.ImportPath, Reason: pkg.Error.Err})
		}
		for _, dep := range pkg.DepsErrors {
			if dep.Err != "" {
				record.Errors = append(record.Errors, dep.Err)
				addGap(RepoGap{Package: pkg.ImportPath, Reason: dep.Err})
			}
		}
		inventory.Packages = append(inventory.Packages, record)
		goFiles := append(append([]string(nil), pkg.GoFiles...), pkg.CgoFiles...)
		sourceFiles := parseRepoFiles(dir, moduleDir, goFiles, fset, addGap, pkg.ImportPath)
		testFiles := parseRepoFiles(dir, moduleDir, append(append([]string(nil), pkg.TestGoFiles...), pkg.XTestGoFiles...), fset, addGap, pkg.ImportPath)
		resolver := &repoTypeResolver{decls: make(map[string]repoTypeDecl)}
		for _, file := range sourceFiles {
			for _, declaration := range file.file.Decls {
				gen, ok := declaration.(*ast.GenDecl)
				if !ok {
					continue
				}
				for _, spec := range gen.Specs {
					typeSpec, ok := spec.(*ast.TypeSpec)
					if !ok || typeSpec.Assign.IsValid() {
						if ok {
							resolver.decls[typeSpec.Name.Name] = repoTypeDecl{expr: typeSpec.Type}
						}
						continue
					}
					resolver.decls[typeSpec.Name.Name] = repoTypeDecl{expr: typeSpec.Type}
				}
			}
		}
		queryKeys := discoverRepoQueryKeys(sourceFiles)
		bodyFields := discoverRepoBodyFields(sourceFiles, resolver)
		hasMain := false
		for _, file := range sourceFiles {
			for _, declaration := range file.file.Decls {
				function, ok := declaration.(*ast.FuncDecl)
				if ok && function.Recv == nil && function.Name.Name == "main" {
					hasMain = true
				}
			}
		}
		listedPackages = append(listedPackages, repoDiscoveryPackage{
			pkg: record, sourceFiles: sourceFiles, queryKeys: queryKeys,
			bodyFields: bodyFields, hasMain: hasMain && !pkg.DepOnly,
		})
		// Dependencies contribute route metadata, never independent targets.
		if pkg.DepOnly {
			continue
		}
		for _, file := range sourceFiles {
			for _, declaration := range file.file.Decls {
				function, ok := declaration.(*ast.FuncDecl)
				if !ok {
					continue
				}
				if function.Recv != nil {
					receiver := repoExprName(function.Recv.List[0].Type)
					addGap(RepoGap{
						Origin: RepoComponent, Package: pkg.ImportPath,
						Symbol: pkg.ImportPath + "." + receiver + "." + function.Name.Name,
						Reason: "methods require a receiver and are not called directly",
					})
					continue
				}
				name := function.Name.Name
				if name == "init" || (name == "main" && pkg.Name == "main") {
					continue
				}
				symbol := pkg.ImportPath + "." + name
				if function.Type.TypeParams != nil {
					addGap(RepoGap{Origin: RepoComponent, Package: pkg.ImportPath, Symbol: symbol, Reason: "generic functions are not supported"})
					continue
				}
				var params []RepoParam
				reason := ""
				for _, field := range function.Type.Params.List {
					if _, ok := field.Type.(*ast.Ellipsis); ok {
						reason = "variadic parameters are not supported"
						break
					}
					typ, err := resolver.resolve(field.Type, nil)
					if err != nil {
						reason = err.Error()
						break
					}
					goType := renderRepoExpr(fset, field.Type)
					names := field.Names
					if len(names) == 0 {
						params = append(params, RepoParam{GoType: goType, Type: typ})
						continue
					}
					for _, param := range names {
						params = append(params, RepoParam{Name: param.Name, GoType: goType, Type: typ})
					}
				}
				if reason != "" {
					addGap(RepoGap{Origin: RepoComponent, Package: pkg.ImportPath, Symbol: symbol, Reason: "unsupported signature: " + reason})
					continue
				}
				inventory.Targets = append(inventory.Targets, RepoTarget{
					Origin: RepoComponent, Package: pkg.ImportPath, Name: name,
					ID: repoClassifyID(RepoComponent, pkg.ImportPath, name), Params: params,
				})
			}
		}
		seenTests := make(map[string]bool)
		for _, file := range testFiles {
			for _, declaration := range file.file.Decls {
				function, ok := declaration.(*ast.FuncDecl)
				if !ok || function.Recv != nil || !strings.HasPrefix(function.Name.Name, "Test") || len(function.Name.Name) <= 4 {
					continue
				}
				name := function.Name.Name
				if name == "TestMain" {
					continue
				}
				if seenTests[name] {
					continue
				}
				seenTests[name] = true
				if len(function.Type.Params.List) != 1 || len(function.Type.Params.List[0].Names) > 1 ||
					(function.Type.Results != nil && len(function.Type.Results.List) != 0) ||
					!repoIsTestingT(function.Type.Params.List[0].Type, file.imports) {
					addGap(RepoGap{Origin: RepoTest, Package: pkg.ImportPath, Symbol: pkg.ImportPath + "." + name, Reason: "unsupported test signature: want func(*testing.T)"})
					continue
				}
				external := false
				for _, testFile := range testFiles {
					if testFile.path == file.path {
						for _, name := range pkg.XTestGoFiles {
							if filepath.Base(testFile.path) == name {
								external = true
							}
						}
					}
				}
				inventory.Targets = append(inventory.Targets, RepoTarget{
					Origin: RepoTest, Package: pkg.ImportPath, Name: name,
					ID: repoClassifyID(RepoTest, pkg.ImportPath, name), External: external,
				})
			}
		}
	}
	byPath := make(map[string]*repoDiscoveryPackage, len(listedPackages))
	for index := range listedPackages {
		byPath[listedPackages[index].pkg.ImportPath] = &listedPackages[index]
	}
	for _, app := range listedPackages {
		if app.pkg.Name != "main" || !app.hasMain {
			continue
		}
		reachablePaths := make([]string, 0)
		for path := range repoReachablePackages(app.pkg.ImportPath, byPath) {
			reachablePaths = append(reachablePaths, path)
		}
		sort.Strings(reachablePaths)
		var routeFiles []repoParsedFile
		var queryKeys []string
		var bodyFields []RepoField
		for _, path := range reachablePaths {
			info := byPath[path]
			routeFiles = append(routeFiles, info.sourceFiles...)
			queryKeys = append(queryKeys, info.queryKeys...)
			bodyFields = append(bodyFields, info.bodyFields...)
		}
		routes, routeGaps := discoverRepoRoutes(routeFiles, moduleDir)
		for _, gap := range routeGaps {
			addGap(gap)
		}
		listener, listenerGaps := discoverRepoListener(app.sourceFiles, moduleDir)
		for _, gap := range listenerGaps {
			gap.Package = app.pkg.ImportPath
			addGap(gap)
		}
		target := RepoTarget{
			Origin: RepoApplication, Package: app.pkg.ImportPath, Name: "main",
			ID:     repoClassifyID(RepoApplication, app.pkg.ImportPath, "main"),
			Routes: routes, QueryKeys: queryKeys, BodyFields: mergeRepoFields(bodyFields),
		}
		if listener.Supported || listener.Kind != "" {
			listenerCopy := listener
			target.Listener = &listenerCopy
		}
		if !listener.Supported {
			addGap(RepoGap{Origin: RepoApplication, Package: app.pkg.ImportPath, Target: target.ID, Reason: "no supported standard Go HTTP listener startup pattern"})
		}
		inventory.Targets = append(inventory.Targets, target)
	}
	sort.Slice(inventory.Targets, func(i, j int) bool {
		left, right := inventory.Targets[i], inventory.Targets[j]
		if left.Package != right.Package {
			return left.Package < right.Package
		}
		if left.Origin != right.Origin {
			return left.Origin < right.Origin
		}
		if left.Name != right.Name {
			return left.Name < right.Name
		}
		return left.ID < right.ID
	})
	for i := range inventory.Targets {
		target := &inventory.Targets[i]
		sort.Slice(target.Routes, func(a, b int) bool {
			left, right := target.Routes[a], target.Routes[b]
			if left.Pattern != right.Pattern {
				return left.Pattern < right.Pattern
			}
			return left.File < right.File
		})
		sort.Strings(target.QueryKeys)
		if target.QueryKeys != nil {
			target.QueryKeys = compactStrings(target.QueryKeys)
		}
		target.BodyFields = sortRepoFields(target.BodyFields)
	}
	sort.Slice(inventory.Gaps, func(i, j int) bool {
		left, right := inventory.Gaps[i], inventory.Gaps[j]
		if left.Package != right.Package {
			return left.Package < right.Package
		}
		if left.Symbol != right.Symbol {
			return left.Symbol < right.Symbol
		}
		if left.Target != right.Target {
			return left.Target < right.Target
		}
		return left.Reason < right.Reason
	})
	return inventory, nil
}

func repoClassifyID(origin, pkg, name string) string {
	return origin + "|" + pkg + "|" + name
}

func repoWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func compactStrings(values []string) []string {
	var out []string
	for _, value := range values {
		if len(out) == 0 || out[len(out)-1] != value {
			out = append(out, value)
		}
	}
	return out
}

func parseRepoFiles(dir, moduleDir string, names []string, fset *token.FileSet, addGap func(RepoGap), importPath string) []repoParsedFile {
	var files []repoParsedFile
	for _, name := range names {
		path := filepath.Join(dir, name)
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			addGap(RepoGap{Package: importPath, Reason: fmt.Sprintf("parse %s: %v", name, err)})
			continue
		}
		rel, err := filepath.Rel(moduleDir, path)
		if err != nil {
			rel = filepath.Base(path)
		}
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
			if alias == "_" || alias == "." {
				continue
			}
			imports[alias] = value
		}
		files = append(files, repoParsedFile{path: path, rel: rel, packagePath: importPath, file: file, imports: imports, fset: fset})
	}
	return files
}

func renderRepoExpr(fset *token.FileSet, expr ast.Expr) string {
	var out bytes.Buffer
	if err := format.Node(&out, fset, expr); err != nil {
		return ""
	}
	return out.String()
}

func repoIsTestingT(expr ast.Expr, imports map[string]string) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	selector, ok := star.X.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "T" {
		return false
	}
	ident, ok := selector.X.(*ast.Ident)
	return ok && imports[ident.Name] == "testing"
}

func repoCallIsHTTPMux(file repoParsedFile, call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch selector.Sel.Name {
	case "Handle", "HandleFunc":
	default:
		return false
	}
	if ident, ok := selector.X.(*ast.Ident); ok {
		if file.imports[ident.Name] == "net/http" {
			return true
		}
	}
	for _, path := range file.imports {
		if path == "net/http" {
			return true
		}
	}
	return false
}

func repoPatternLiteral(call *ast.CallExpr) (string, bool) {
	if len(call.Args) == 0 {
		return "", false
	}
	literal, ok := call.Args[0].(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(literal.Value)
	if err != nil {
		return "", false
	}
	return value, true
}

func repoStringLiteral(expr ast.Expr) (string, bool) {
	literal, ok := expr.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(literal.Value)
	if err != nil {
		return "", false
	}
	return value, true
}

func repoParsePattern(pattern string) (method, path string, ok bool) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return "", "", false
	}
	method = ""
	path = pattern
	if before, after, found := strings.Cut(pattern, " "); found {
		switch before {
		case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE":
			method, path = before, strings.TrimSpace(after)
		}
	}
	if path == "" || !strings.HasPrefix(path, "/") {
		return "", "", false
	}
	return method, path, true
}

func repoExprName(expr ast.Expr) string {
	switch value := expr.(type) {
	case *ast.Ident:
		return value.Name
	case *ast.SelectorExpr:
		prefix := repoExprName(value.X)
		if prefix == "" {
			return value.Sel.Name
		}
		return prefix + "." + value.Sel.Name
	case *ast.ParenExpr:
		return repoExprName(value.X)
	case *ast.StarExpr:
		return repoExprName(value.X)
	}
	return ""
}

func discoverRepoRoutes(files []repoParsedFile, moduleDir string) ([]RepoRoute, []RepoGap) {
	var routes []RepoRoute
	var gaps []RepoGap
	seen := make(map[string]bool)
	for _, file := range files {
		ast.Inspect(file.file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || !repoCallIsHTTPMux(file, call) {
				return true
			}
			pattern, literal := repoPatternLiteral(call)
			if !literal {
				position := file.fset.Position(call.Pos())
				gaps = append(gaps, RepoGap{
					Origin: RepoApplication, Package: file.packagePath, Target: "route",
					Symbol: fmt.Sprintf("%s:%d", file.rel, position.Line),
					Reason: "unable to statically discover a dynamic ServeMux route",
				})
				return true
			}
			method, path, ok := repoParsePattern(pattern)
			if !ok {
				gaps = append(gaps, RepoGap{
					Origin: RepoApplication, Package: file.packagePath, Target: "route",
					Symbol: fmt.Sprintf("%s:%d", file.rel, file.fset.Position(call.Pos()).Line),
					Reason: fmt.Sprintf("unsupported ServeMux pattern %q", pattern),
				})
				return true
			}
			key := pattern + "\x00" + file.rel + "\x00" + strconv.Itoa(file.fset.Position(call.Pos()).Line)
			if seen[key] {
				return true
			}
			seen[key] = true
			handler := ""
			if len(call.Args) > 1 {
				handler = repoExprName(call.Args[1])
			}
			routes = append(routes, RepoRoute{
				Pattern: pattern, Method: method, Path: path, Handler: handler,
				Package: file.packagePath, File: file.rel, Line: file.fset.Position(call.Pos()).Line,
			})
			return true
		})
	}
	return routes, gaps
}

func discoverRepoListener(files []repoParsedFile, moduleDir string) (RepoListener, []RepoGap) {
	var listener RepoListener
	var gaps []RepoGap
	for _, file := range files {
		httpImported := false
		netImported := false
		for _, path := range file.imports {
			if path == "net/http" {
				httpImported = true
			}
			if path == "net" {
				netImported = true
			}
		}
		ast.Inspect(file.file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch selector.Sel.Name {
			case "ListenAndServe", "ListenAndServeTLS":
				if !httpImported {
					return true
				}
				if selector.Sel.Name == "ListenAndServeTLS" {
					gaps = append(gaps, RepoGap{
						Origin: RepoApplication, Target: "listener",
						Symbol: fmt.Sprintf("%s:%d", file.rel, file.fset.Position(call.Pos()).Line),
						Reason: "TLS listeners are not supported",
					})
					return true
				}
				if listener.Supported {
					return true
				}
				listener.Supported = true
				listener.Kind = "http.ListenAndServe"
				if ident, ok := selector.X.(*ast.Ident); ok {
					if file.imports[ident.Name] == "net/http" {
						listener.Kind = "http.ListenAndServe"
					} else {
						listener.Kind = "http.Server.ListenAndServe"
					}
				} else {
					listener.Kind = "http.Server.ListenAndServe"
				}
				if len(call.Args) > 0 {
					if address, ok := repoStringLiteral(call.Args[0]); ok {
						listener.Address = address
					}
				}
			case "Listen":
				if !netImported {
					return true
				}
				if ident, ok := selector.X.(*ast.Ident); ok && file.imports[ident.Name] != "net" {
					return true
				}
				if len(call.Args) < 2 {
					return true
				}
				network, ok := repoStringLiteral(call.Args[0])
				if !ok || network != "tcp" && network != "tcp4" {
					return true
				}
				if !listener.Supported {
					listener.Supported = true
					listener.Kind = "net.Listen"
				}
				if address, ok := repoStringLiteral(call.Args[1]); ok && listener.Address == "" {
					listener.Address = address
				}
			}
			return true
		})
	}
	return listener, gaps
}

func discoverRepoQueryKeys(files []repoParsedFile) []string {
	keys := make(map[string]bool)
	for _, file := range files {
		ast.Inspect(file.file, func(node ast.Node) bool {
			switch value := node.(type) {
			case *ast.CallExpr:
				selector, ok := value.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				name := selector.Sel.Name
				if (name == "Get" || name == "Has") && len(value.Args) == 1 {
					if queryCall, ok := selector.X.(*ast.CallExpr); ok {
						if querySelector, ok := queryCall.Fun.(*ast.SelectorExpr); ok && querySelector.Sel.Name == "Query" {
							if key, ok := repoStringLiteral(value.Args[0]); ok {
								keys[key] = true
							}
						}
					}
				}
				if (name == "FormValue" || name == "PostFormValue") && len(value.Args) == 1 {
					if key, ok := repoStringLiteral(value.Args[0]); ok {
						keys[key] = true
					}
				}
			case *ast.IndexExpr:
				key, ok := repoStringLiteral(value.Index)
				if !ok {
					return true
				}
				call, ok := value.X.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if ok && selector.Sel.Name == "Query" {
					keys[key] = true
				}
			}
			return true
		})
	}
	result := make([]string, 0, len(keys))
	for key := range keys {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}

func discoverRepoBodyFields(files []repoParsedFile, resolver *repoTypeResolver) []RepoField {
	fields := make(map[string]RepoField)
	for _, file := range files {
		for _, declaration := range file.file.Decls {
			gen, ok := declaration.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				typeSpec, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				structType, ok := typeSpec.Type.(*ast.StructType)
				if !ok {
					continue
				}
				hasTag := false
				for _, field := range structType.Fields.List {
					if field.Tag != nil {
						hasTag = true
					}
				}
				if !hasTag {
					continue
				}
				for _, field := range structType.Fields.List {
					if len(field.Names) == 0 || field.Tag == nil {
						continue
					}
					raw, err := strconv.Unquote(field.Tag.Value)
					if err != nil {
						continue
					}
					jsonTag := reflect.StructTag(raw).Get("json")
					if jsonTag == "" {
						continue
					}
					parts := strings.Split(jsonTag, ",")
					jsonName := parts[0]
					if jsonName == "-" {
						continue
					}
					omitEmpty := false
					for _, option := range parts[1:] {
						if option == "omitempty" {
							omitEmpty = true
						}
					}
					typ, err := resolver.resolve(field.Type, nil)
					if err != nil {
						continue
					}
					for _, name := range field.Names {
						if !ast.IsExported(name.Name) {
							continue
						}
						jsonFieldName := jsonName
						if jsonFieldName == "" {
							jsonFieldName = name.Name
						}
						fields[jsonFieldName] = RepoField{
							Name: jsonFieldName, GoName: name.Name, Type: typ, OmitEmpty: omitEmpty,
						}
					}
				}
			}
		}
	}
	result := make([]RepoField, 0, len(fields))
	for _, field := range fields {
		result = append(result, field)
	}
	return sortRepoFields(result)
}

func sortRepoFields(fields []RepoField) []RepoField {
	sort.Slice(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
	return fields
}

func mergeRepoFields(fields []RepoField) []RepoField {
	merged := make(map[string]RepoField, len(fields))
	for _, field := range fields {
		merged[field.Name] = field
	}
	result := make([]RepoField, 0, len(merged))
	for _, field := range merged {
		result = append(result, field)
	}
	return sortRepoFields(result)
}

func (r *repoTypeResolver) resolve(expr ast.Expr, seen map[string]bool) (RepoType, error) {
	if seen == nil {
		seen = make(map[string]bool)
	}
	switch value := expr.(type) {
	case *ast.ParenExpr:
		return r.resolve(value.X, seen)
	case *ast.Ident:
		switch value.Name {
		case "bool":
			return RepoType{Kind: "bool"}, nil
		case "string":
			return RepoType{Kind: "string"}, nil
		case "int":
			return RepoType{Kind: "int", Bits: 64, Signed: true}, nil
		case "int8":
			return RepoType{Kind: "int", Bits: 8, Signed: true}, nil
		case "int16":
			return RepoType{Kind: "int", Bits: 16, Signed: true}, nil
		case "int32", "rune":
			return RepoType{Kind: "int", Bits: 32, Signed: true}, nil
		case "int64":
			return RepoType{Kind: "int", Bits: 64, Signed: true}, nil
		case "uint8", "byte":
			return RepoType{Kind: "uint", Bits: 8}, nil
		case "uint16":
			return RepoType{Kind: "uint", Bits: 16}, nil
		case "uint32":
			return RepoType{Kind: "uint", Bits: 32}, nil
		case "uint64":
			return RepoType{Kind: "uint", Bits: 64}, nil
		case "uint", "uintptr":
			return RepoType{Kind: "uint", Bits: 64}, nil
		case "float32":
			return RepoType{Kind: "float", Bits: 32}, nil
		case "float64":
			return RepoType{Kind: "float", Bits: 64}, nil
		case "any", "error", "comparable":
			return RepoType{}, fmt.Errorf("interface type %s is not supported", value.Name)
		case "complex64", "complex128":
			return RepoType{}, fmt.Errorf("complex type %s is not supported", value.Name)
		}
		declaration, ok := r.decls[value.Name]
		if !ok {
			return RepoType{}, fmt.Errorf("unresolved type %s", value.Name)
		}
		if seen[value.Name] {
			return RepoType{}, fmt.Errorf("recursive type %s is not supported", value.Name)
		}
		seen[value.Name] = true
		resolved, err := r.resolve(declaration.expr, seen)
		delete(seen, value.Name)
		if err != nil {
			return RepoType{}, err
		}
		if resolved.Name == "" {
			resolved.Name = value.Name
		}
		return resolved, nil
	case *ast.ArrayType:
		if value.Len != nil {
			return RepoType{}, errors.New("array types are not supported")
		}
		element, err := r.resolve(value.Elt, seen)
		if err != nil {
			return RepoType{}, err
		}
		if element.Kind == "uint" && element.Bits == 8 && element.Name == "" {
			return RepoType{Kind: "bytes", Elem: &element}, nil
		}
		return RepoType{Kind: "slice", Elem: &element}, nil
	case *ast.StarExpr:
		element, err := r.resolve(value.X, seen)
		if err != nil {
			return RepoType{}, err
		}
		return RepoType{Kind: "pointer", Elem: &element}, nil
	case *ast.StructType:
		fields := make([]RepoField, 0, len(value.Fields.List))
		for _, field := range value.Fields.List {
			if len(field.Names) == 0 {
				return RepoType{}, errors.New("embedded struct fields are not supported")
			}
			typ, err := r.resolve(field.Type, seen)
			if err != nil {
				return RepoType{}, err
			}
			jsonName := ""
			omitEmpty := false
			if field.Tag != nil {
				if raw, err := strconv.Unquote(field.Tag.Value); err == nil {
					jsonTag := reflect.StructTag(raw).Get("json")
					if jsonTag != "" {
						parts := strings.Split(jsonTag, ",")
						jsonName = parts[0]
						if jsonName == "-" {
							continue
						}
						for _, option := range parts[1:] {
							if option == "omitempty" {
								omitEmpty = true
							}
						}
					}
				}
			}
			for _, name := range field.Names {
				if !ast.IsExported(name.Name) {
					continue
				}
				fieldName := jsonName
				if fieldName == "" {
					fieldName = name.Name
				}
				fields = append(fields, RepoField{Name: fieldName, GoName: name.Name, Type: typ, OmitEmpty: omitEmpty})
			}
		}
		sortRepoFields(fields)
		return RepoType{Kind: "struct", Fields: fields}, nil
	case *ast.SelectorExpr:
		return RepoType{}, fmt.Errorf("imported type %s is not supported", renderTypeExpr(value))
	case *ast.InterfaceType:
		return RepoType{}, errors.New("interface types are not supported")
	case *ast.MapType:
		return RepoType{}, errors.New("map types are not supported")
	case *ast.ChanType:
		return RepoType{}, errors.New("channel types are not supported")
	case *ast.FuncType:
		return RepoType{}, errors.New("function types are not supported")
	case *ast.Ellipsis:
		return RepoType{}, errors.New("variadic parameters are not supported")
	case *ast.IndexExpr, *ast.IndexListExpr:
		return RepoType{}, errors.New("generic type instantiations are not supported")
	default:
		return RepoType{}, fmt.Errorf("type %T is not supported", expr)
	}
}

func renderTypeExpr(expr ast.Expr) string {
	var out bytes.Buffer
	_ = format.Node(&out, token.NewFileSet(), expr)
	if out.Len() == 0 {
		return fmt.Sprintf("%T", expr)
	}
	return out.String()
}

// repoParsePatternParts splits a literal ServeMux pattern into method and path.
func repoParsePatternParts(pattern string) (method, path string) {
	_, parsed, ok := repoParsePattern(pattern)
	if !ok {
		return "", ""
	}
	if before, _, found := strings.Cut(strings.TrimSpace(pattern), " "); found {
		switch before {
		case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE":
			method = before
		}
	}
	return method, parsed
}

// osStat is a small indirection used by tests to snapshot module state.
func osStat(path string) (os.FileInfo, error) { return os.Stat(path) }
