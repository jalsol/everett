//go:build !sim

package replay

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
)

type repoEdit struct {
	start int
	end   int
	text  string
}

func instrumentRepoPackage(packageDir string, pkg RepoPackage, routesOnly bool) error {
	for _, name := range pkg.GoFiles {
		if err := instrumentRepoFileMode(filepath.Join(packageDir, name), routesOnly); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func instrumentRepoFile(path string) error {
	return instrumentRepoFileMode(path, false)
}

func instrumentRepoFileMode(path string, routesOnly bool) error {
	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, source, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	imports := make(map[string]string)
	for _, spec := range file.Imports {
		value, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		alias := value
		for index := len(alias) - 1; index >= 0; index-- {
			if alias[index] == '/' {
				alias = alias[index+1:]
				break
			}
		}
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		if alias == "_" || alias == "." {
			continue
		}
		imports[alias] = value
	}
	offset := func(position token.Pos) int { return fset.Position(position).Offset }
	var edits []repoEdit
	var httpAlias, logAlias, netAlias, osAlias string
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if repoCallIsHTTPMux(repoParsedFile{imports: imports}, call) && len(call.Args) > 1 {
			pattern, ok := repoPatternLiteral(call)
			if !ok {
				return true
			}
			if _, _, valid := repoParsePattern(pattern); !valid {
				return true
			}
			handler := call.Args[1]
			start, end := offset(handler.Pos()), offset(handler.End())
			if start < 0 || end < start || end > len(source) {
				return true
			}
			wrapper := "everettRepoWrapFunc"
			if selector.Sel.Name == "Handle" {
				wrapper = "everettRepoWrapHandler"
			}
			edits = append(edits, repoEdit{
				start: start, end: end,
				text: fmt.Sprintf("%s(%s, %s)", wrapper, strconv.Quote(pattern), string(source[start:end])),
			})
			return true
		}
		if routesOnly {
			return true
		}
		switch selector.Sel.Name {
		case "Exit":
			ident, ok := selector.X.(*ast.Ident)
			if !ok || imports[ident.Name] != "os" {
				return true
			}
			osAlias = ident.Name
			start, end := offset(call.Fun.Pos()), offset(call.Fun.End())
			if start >= 0 && end >= start && end <= len(source) {
				edits = append(edits, repoEdit{start: start, end: end, text: "everettRepoExit"})
			}
		case "Fatal", "Fatalf", "Fatalln":
			ident, ok := selector.X.(*ast.Ident)
			if !ok || imports[ident.Name] != "log" {
				return true
			}
			logAlias = ident.Name
			start, end := offset(call.Fun.Pos()), offset(call.Fun.End())
			if start >= 0 && end >= start && end <= len(source) {
				edits = append(edits, repoEdit{start: start, end: end, text: "everettRepo" + selector.Sel.Name})
			}
		case "ListenAndServe":
			if ident, ok := selector.X.(*ast.Ident); ok && imports[ident.Name] == "net/http" {
				httpAlias = ident.Name
				start, end := offset(call.Fun.Pos()), offset(call.Fun.End())
				if start >= 0 && end >= start && end <= len(source) {
					edits = append(edits, repoEdit{start: start, end: end, text: "everettRepoListenAndServe"})
				}
				return true
			}
			receiverStart, receiverEnd := offset(selector.X.Pos()), offset(selector.X.End())
			start, end := offset(call.Pos()), offset(call.End())
			if receiverStart >= 0 && receiverEnd <= len(source) && start >= 0 && end <= len(source) {
				edits = append(edits, repoEdit{
					start: start, end: end,
					text: "everettRepoListenServer(" + string(source[receiverStart:receiverEnd]) + ")",
				})
			}
		case "Listen":
			ident, ok := selector.X.(*ast.Ident)
			if !ok || imports[ident.Name] != "net" {
				return true
			}
			netAlias = ident.Name
			start, end := offset(call.Fun.Pos()), offset(call.Fun.End())
			if start >= 0 && end >= start && end <= len(source) {
				edits = append(edits, repoEdit{start: start, end: end, text: "everettRepoNetListen"})
			}
		}
		return true
	})
	if len(edits) == 0 {
		return nil
	}
	sort.Slice(edits, func(i, j int) bool {
		if edits[i].start != edits[j].start {
			return edits[i].start < edits[j].start
		}
		return edits[i].end < edits[j].end
	})
	for index := 1; index < len(edits); index++ {
		if edits[index].start < edits[index-1].end {
			return fmt.Errorf("overlapping instrumentation edits")
		}
	}
	for index := len(edits) - 1; index >= 0; index-- {
		edit := edits[index]
		updated := make([]byte, 0, len(source)-(edit.end-edit.start)+len(edit.text))
		updated = append(updated, source[:edit.start]...)
		updated = append(updated, edit.text...)
		updated = append(updated, source[edit.end:]...)
		source = updated
	}
	if logAlias != "" {
		source = append(source, []byte("\nvar _ = "+logAlias+".Fatal\n")...)
	}
	if osAlias != "" {
		source = append(source, []byte("\nvar _ = "+osAlias+".Exit\n")...)
	}
	if httpAlias != "" {
		source = append(source, []byte("\nvar _ = "+httpAlias+".ListenAndServe\n")...)
	}
	if netAlias != "" {
		source = append(source, []byte("\nvar _ = "+netAlias+".Listen\n")...)
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, source, info.Mode().Perm())
}
