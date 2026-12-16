//go:build !sim

package replay

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeRepoTestModule(t *testing.T) string {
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
	write(filepath.Join(root, "go.mod"), "module example.com/discover\n\ngo 1.26.12\n\nrequire github.com/neria-cloud/gosim v0.9.2\n\ntool github.com/neria-cloud/gosim/cmd/gosim\n")
	write(filepath.Join(root, "main.go"), `package main

import (
	"encoding/json"
	"net/http"
)

type order struct {
	Name string `+"`json:\"name\"`"+`
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"id": r.PathValue("id")})
	})
	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		var input order
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			panic(err)
		}
		json.NewEncoder(w).Encode(map[string]string{"id": "abc"})
	})
	http.ListenAndServe("127.0.0.1:0", mux)
}
`)
	return root
}

func TestRepositoryCampaignAndReplay(t *testing.T) {
	if testing.Short() {
		t.Skip("builds GoSim workers")
	}
	root := writeRepoTestModule(t)
	t.Chdir(root)
	before, err := repoSourceDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, ".gosim", "findings")
	summary, err := RunRepository(context.Background(), RepositoryRequest{
		Pattern: "./...", Runs: 5, WallTime: 120 * time.Second, Seeds: []int64{1},
		CampaignSeed: 1, Output: output, Policy: Guided,
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.ExitCode != 1 || summary.Repository == nil {
		t.Fatalf("expected a confirmed finding: %+v", summary)
	}
	if len(summary.Findings) == 0 || !summary.Findings[0].Confirmed || summary.Findings[0].Origin != RepoApplication {
		t.Fatalf("expected a confirmed application finding: %+v", summary.Findings)
	}
	for _, finding := range summary.Findings {
		info, err := os.Stat(finding.Artifact)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("artifact permissions = %o", info.Mode().Perm())
		}
		evidence, err := os.Stat(finding.Evidence)
		if err != nil {
			t.Fatal(err)
		}
		if evidence.Mode().Perm() != 0o600 {
			t.Fatalf("evidence permissions = %o", evidence.Mode().Perm())
		}
	}
	after, err := repoSourceDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatal("repository campaign changed the original source or module metadata")
	}
	if _, err := os.Stat(filepath.Join(root, "everett_repo_harness_test.go")); !os.IsNotExist(err) {
		t.Fatalf("generated harness was left in the checkout: %v", err)
	}
	artifactPath := summary.Findings[0].Artifact
	exact, err := ReplayProgram(context.Background(), Request{Mode: "exact", Artifact: artifactPath})
	if err != nil || exact.ExitCode != 1 {
		t.Fatalf("exact replay: %+v err=%v", exact, err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(`package main

import "net/http"

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {})
	http.ListenAndServe("127.0.0.1:0", mux)
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := ReplayProgram(context.Background(), Request{Mode: "exact", Artifact: artifactPath})
	if err != nil || changed.ExitCode != 2 {
		t.Fatalf("changed source exact replay: %+v err=%v", changed, err)
	}
	regression, err := ReplayProgram(context.Background(), Request{Mode: "regression", Artifact: artifactPath})
	if err != nil || regression.ExitCode != 0 {
		t.Fatalf("regression replay of a fix: %+v err=%v", regression, err)
	}
}
