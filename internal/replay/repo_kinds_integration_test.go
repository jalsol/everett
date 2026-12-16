//go:build !sim

package replay

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeRepoKindsModule(t *testing.T) string {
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
	write(filepath.Join(root, "go.mod"), "module example.com/kinds\n\ngo 1.26.12\n\nrequire github.com/neria-cloud/gosim v0.9.2\n\ntool github.com/neria-cloud/gosim/cmd/gosim\n")
	write(filepath.Join(root, "plain", "plain_test.go"), `package plain

import "testing"

func TestPass(t *testing.T) {
	t.Cleanup(func() {})
}

func TestSkip(t *testing.T) {
	t.Skip("intentional skip")
}

func TestFail(t *testing.T) {
	t.Fatal("intentional failure")
}
`)
	write(filepath.Join(root, "calc", "calc.go"), `package calc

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

func Divide(a, b int) int { return a / b }

func UseInput(input Input) int { return input.A + input.Inner.N + len(input.Values) }

func NilDeref(p *int) int { return *p }

func Skipped(db *sql.DB) int { return 1 }
`)
	write(filepath.Join(root, "server", "main.go"), `package main

import (
	"encoding/json"
	"net/http"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"id": "42"})
	})
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"id": r.PathValue("id")})
	})
	mux.HandleFunc("DELETE /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /err", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	http.ListenAndServe("127.0.0.1:0", mux)
}
`)
	return root
}

func TestRepositoryKindsCampaign(t *testing.T) {
	if testing.Short() {
		t.Skip("builds GoSim workers")
	}
	root := writeRepoKindsModule(t)
	t.Chdir(root)
	inventory, err := DiscoverRepository(context.Background(), "./...")
	if err != nil {
		t.Fatal(err)
	}
	origins := map[string]int{}
	for _, target := range inventory.Targets {
		origins[target.Origin]++
	}
	if origins[RepoApplication] != 1 || origins[RepoTest] != 3 || origins[RepoComponent] != 3 {
		t.Fatalf("origins: %v", origins)
	}
	foundSkip := false
	for _, gap := range inventory.Gaps {
		if gap.Symbol == "example.com/kinds/calc.Skipped" {
			foundSkip = true
		}
	}
	if !foundSkip {
		t.Fatalf("missing unsupported function gap: %+v", inventory.Gaps)
	}
	summary, err := RunRepository(context.Background(), RepositoryRequest{
		Pattern: "./...", Runs: 15, WallTime: 120 * time.Second, Seeds: []int64{1, 2},
		CampaignSeed: 1, Output: filepath.Join(root, ".gosim", "findings"), Policy: Guided,
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.ExitCode != 1 {
		t.Fatalf("expected findings: %+v", summary)
	}
	var componentFinding *FindingReport
	var testFinding *FindingReport
	for index := range summary.Findings {
		finding := &summary.Findings[index]
		if !finding.Confirmed {
			continue
		}
		if finding.Origin == RepoComponent && componentFinding == nil {
			componentFinding = finding
		}
		if finding.Origin == RepoTest && testFinding == nil {
			testFinding = finding
		}
	}
	if componentFinding == nil || testFinding == nil {
		t.Fatalf("missing confirmed origins: %+v", summary.Findings)
	}
	exact, err := ReplayProgram(context.Background(), Request{Mode: "exact", Artifact: componentFinding.Artifact})
	if err != nil || exact.ExitCode != 1 {
		t.Fatalf("component exact replay: %+v err=%v", exact, err)
	}
	healthy, err := RunRepository(context.Background(), RepositoryRequest{
		Pattern: "./server", Runs: 3, WallTime: 120 * time.Second, Seeds: []int64{1},
		CampaignSeed: 1, Output: filepath.Join(root, ".gosim", "healthy"), Policy: Guided,
	})
	if err != nil {
		t.Fatal(err)
	}
	if healthy.ExitCode != 0 || len(healthy.Findings) != 0 {
		t.Fatalf("healthy server should be clean: %+v", healthy)
	}
	for _, target := range healthy.Repository.Targets {
		for _, route := range target.Routes {
			if route.Route == "POST /orders" && route.Attempted == 0 {
				t.Fatalf("route not attempted: %+v", target.Routes)
			}
		}
	}
}
