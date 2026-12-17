//go:build !sim

package replay

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRepoDiscoveryModule(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "go.mod"), "module example.com/unit\n\ngo 1.26.12\n")
	write(filepath.Join(root, "cmd", "server", "main.go"), `package main

import (
	"encoding/json"
	"net/http"
)

type earlier struct {
	Old int `+"`json:\"name\"`"+`
}

type input struct {
	Name string `+"`json:\"name,omitempty\"`"+`
	Ignored int `+"`json:\"-\"`"+`
	Untagged string
}

func init() { panic("discovery must not execute initializers") }

func handler(w http.ResponseWriter, r *http.Request) {}

func main() {
	http.HandleFunc("GET /default", handler)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /explicit", func(w http.ResponseWriter, r *http.Request) {
		var value input
		json.NewDecoder(r.Body).Decode(&value)
		_ = r.URL.Query().Get("q")
		_ = r.FormValue("limit")
	})
	mux.HandleFunc("/missing/{id}", handler)
	dynamic := "/dynamic"
	mux.HandleFunc(dynamic, handler)
	server := &http.Server{Addr: ":8080", Handler: mux}
	server.ListenAndServe()
}
`)
	write(filepath.Join(root, "lib", "lib.go"), `package lib

import "database/sql"

type Inner struct {
	N int
}

type Input struct {
	A      int
	Inner  Inner
	Values []int
	Ptr    **int
}

func Add(a, b int) int { return a + b }

func WithStruct(input Input) int { return input.A }

func Generic[T any](value T) T { return value }

func Variadic(values ...int) {}

func Interface(value any) {}

func Imported(db *sql.DB) {}

func (i Inner) Method() int { return i.N }
`)
	write(filepath.Join(root, "lib", "lib_test.go"), `package lib

import "testing"

func TestGood(t *testing.T) {}

func TestBad(t *testing.T, n int) {}
`)
	write(filepath.Join(root, "broken", "broken.go"), "package broken\n\nfunc Bad(\n")
	return root
}

func TestDiscoverRepositoryClassifiesAndStaysDeterministic(t *testing.T) {
	root := writeRepoDiscoveryModule(t)
	t.Chdir(root)
	first, err := DiscoverRepository(context.Background(), "./...")
	if err != nil {
		t.Fatal(err)
	}
	second, err := DiscoverRepository(context.Background(), "./...")
	if err != nil {
		t.Fatal(err)
	}
	firstJSON, _ := json.Marshal(first)
	secondJSON, _ := json.Marshal(second)
	if string(firstJSON) != string(secondJSON) {
		t.Fatalf("repeated discovery changed:\n%s\n%s", firstJSON, secondJSON)
	}
	var application, component, testTargets int
	for _, target := range first.Targets {
		switch target.Origin {
		case RepoApplication:
			application++
			if target.Package != "example.com/unit/cmd/server" || len(target.Routes) != 3 {
				t.Fatalf("application target: %+v", target)
			}
			if target.Listener == nil || !target.Listener.Supported || target.Listener.Kind != "http.Server.ListenAndServe" {
				t.Fatalf("listener: %+v", target.Listener)
			}
			if len(target.QueryKeys) != 2 || target.QueryKeys[0] != "limit" || target.QueryKeys[1] != "q" {
				t.Fatalf("query keys: %+v", target.QueryKeys)
			}
			if len(target.BodyFields) != 1 || target.BodyFields[0].Name != "name" ||
				target.BodyFields[0].GoName != "Name" || !target.BodyFields[0].OmitEmpty {
				t.Fatalf("body fields: %+v", target.BodyFields)
			}
		case RepoComponent:
			component++
		case RepoTest:
			testTargets++
		}
	}
	if application != 1 || testTargets != 1 || component < 2 {
		t.Fatalf("target counts: application=%d test=%d component=%d", application, testTargets, component)
	}
	reasons := make(map[string]string)
	for _, gap := range first.Gaps {
		reasons[gap.Symbol] = gap.Reason
	}
	for symbol, want := range map[string]string{
		"example.com/unit/lib.Generic":      "generic",
		"example.com/unit/lib.Variadic":     "variadic",
		"example.com/unit/lib.Interface":    "interface",
		"example.com/unit/lib.Imported":     "imported type",
		"example.com/unit/lib.Inner.Method": "methods require a receiver",
		"example.com/unit/lib.TestBad":      "unsupported test signature",
	} {
		if !strings.Contains(reasons[symbol], want) {
			t.Fatalf("gap for %s = %q, want %q in %+v", symbol, reasons[symbol], want, first.Gaps)
		}
	}
	dynamicGap := false
	for _, gap := range first.Gaps {
		if strings.Contains(gap.Reason, "dynamic ServeMux route") {
			dynamicGap = true
			break
		}
	}
	if !dynamicGap {
		t.Fatalf("dynamic route gap missing: %+v", first.Gaps)
	}
}

func TestDiscoverRepositoryReportsBrokenPackages(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/broken\n\ngo 1.26.12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bad.go"), []byte("package broken\n\nfunc Bad(\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	inventory, err := DiscoverRepository(context.Background(), "./...")
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Gaps) == 0 {
		t.Fatal("broken package produced no gap")
	}
}

func TestDiscoverRepositoryFindsRoutesInImportedPackages(t *testing.T) {
	root := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "go.mod"), "module example.com/layout\n\ngo 1.26.12\n")
	write(filepath.Join(root, "main.go"), `package main

import (
	"net/http"

	"example.com/layout/routes"
)

func main() {
	routes.Register()
	http.ListenAndServe(":8080", nil)
}
`)
	write(filepath.Join(root, "routes", "routes.go"), `package routes

import (
	"encoding/json"
	"net/http"
)

type input struct {
	Name string `+"`json:\"name\"`"+`
}

func Register() {
	http.HandleFunc("POST /ok", func(w http.ResponseWriter, r *http.Request) {
		var value input
		json.NewDecoder(r.Body).Decode(&value)
		_ = r.URL.Query().Get("q")
	})
}
`)
	t.Chdir(root)
	single, err := DiscoverRepository(context.Background(), ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(single.Targets) != 1 || single.Targets[0].Origin != RepoApplication || len(single.Targets[0].Routes) != 1 || single.Targets[0].Routes[0].Package != "example.com/layout/routes" {
		t.Fatalf("narrow pattern must include imported routes without adding component targets: %+v", single.Targets)
	}
	inventory, err := DiscoverRepository(context.Background(), "./...")
	if err != nil {
		t.Fatal(err)
	}
	var apps int
	for _, target := range inventory.Targets {
		if target.Origin != "application" {
			continue
		}
		apps++
		if len(target.Routes) != 1 {
			t.Fatalf("routes: %+v", target.Routes)
		}
		route := target.Routes[0]
		if route.Pattern != "POST /ok" || route.Package != "example.com/layout/routes" {
			t.Fatalf("cross-package route: %+v", route)
		}
		if len(target.QueryKeys) != 1 || target.QueryKeys[0] != "q" {
			t.Fatalf("query keys: %+v", target.QueryKeys)
		}
		if len(target.BodyFields) != 1 || target.BodyFields[0].Name != "name" {
			t.Fatalf("body fields: %+v", target.BodyFields)
		}
	}
	if apps != 1 {
		t.Fatalf("application targets = %d, inventory: %+v", apps, inventory)
	}
}
