//go:build !sim

package replay

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrepareRepoWorkspaceCopiesAndPreservesSource(t *testing.T) {
	root := writeRepoTestModule(t)
	t.Chdir(root)
	if err := os.MkdirAll(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "assets", "embedded.txt"), []byte("embedded asset\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "evidence"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "evidence", "old.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("assets", "embedded.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	beforeDigest, err := repoSourceDigest(root, filepath.Join(root, "evidence"))
	if err != nil {
		t.Fatal(err)
	}
	inventory, err := DiscoverRepository(context.Background(), "./...")
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := prepareRepoWorkspace(context.Background(), inventory, inventory.Targets, filepath.Join(root, "evidence"))
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.close()
	for _, relative := range []string{
		"main.go", "go.mod", "go.sum", "assets/embedded.txt",
		"everett_repo_instrument.go", "everett_repo_harness_test.go",
	} {
		if _, err := os.Stat(filepath.Join(workspace.Root, relative)); err != nil {
			t.Fatalf("copied module missing %s: %v", relative, err)
		}
	}
	if _, err := os.Stat(filepath.Join(workspace.Root, "evidence")); !os.IsNotExist(err) {
		t.Fatalf("output directory was copied: %v", err)
	}
	link, err := os.Lstat(filepath.Join(workspace.Root, "link.txt"))
	if err != nil || link.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("internal symlink was not preserved: %+v %v", link, err)
	}
	moduleData, err := os.ReadFile(filepath.Join(workspace.Root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tool github.com/neria-cloud/gosim/cmd/gosim", "github.com/neria-cloud/gosim v0.9.2", "golang.org/x/tools v0.27.0"} {
		if !strings.Contains(string(moduleData), want) {
			t.Fatalf("copied go.mod lacks %q:\n%s", want, moduleData)
		}
	}
	config, err := os.ReadFile(filepath.Join(workspace.Root, "gosim.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(config), `"features":["rt","net"]`) {
		t.Fatalf("copied gosim.json lacks required features: %s", config)
	}
	afterDigest, err := repoSourceDigest(root, filepath.Join(root, "evidence"))
	if err != nil {
		t.Fatal(err)
	}
	if beforeDigest != afterDigest {
		t.Fatal("preparation changed original source or module metadata")
	}
	if workspace.harnessDigestFor("example.com/discover") == "" {
		t.Fatal("missing harness digest")
	}
	tempRoot := workspace.Root
	workspace.close()
	if _, err := os.Stat(tempRoot); !os.IsNotExist(err) {
		t.Fatalf("workspace was not removed: %v", err)
	}
}

func TestPrepareRepoWorkspaceRejectsEscapingLinks(t *testing.T) {
	root := writeRepoTestModule(t)
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "outside.txt")
	if err := os.WriteFile(outside, []byte("outside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape.txt")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	inventory, err := DiscoverRepository(context.Background(), "./...")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prepareRepoWorkspace(context.Background(), inventory, inventory.Targets, filepath.Join(root, ".gosim", "findings")); err == nil ||
		!strings.Contains(err.Error(), "escapes") {
		t.Fatalf("escaping link was accepted: %v", err)
	}
}

func TestPrepareRepoWorkspaceMergesExistingSimulatorConfig(t *testing.T) {
	root := writeRepoTestModule(t)
	original := "{\"schema\":2,\"features\":[\"rt\",\"fs\"],\"simulation_os\":\"linux\"}\n"
	if err := os.WriteFile(filepath.Join(root, "gosim.json"), []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	inventory, err := DiscoverRepository(context.Background(), "./...")
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := prepareRepoWorkspace(context.Background(), inventory, inventory.Targets, filepath.Join(root, ".gosim", "findings"))
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.close()
	copied, err := os.ReadFile(filepath.Join(workspace.Root, "gosim.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(copied), `"features":["rt","fs","net"]`) {
		t.Fatalf("copied config did not keep existing features: %s", copied)
	}
	after, err := os.ReadFile(filepath.Join(root, "gosim.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != original {
		t.Fatalf("original config changed:\n%s", after)
	}
}

func TestPrepareRepoWorkspaceInstrumentsImportedRoutePackages(t *testing.T) {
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

import "net/http"

func Register() {
	http.HandleFunc("GET /ok", func(w http.ResponseWriter, r *http.Request) {})
}
`)
	t.Chdir(root)
	inventory, err := DiscoverRepository(context.Background(), "./...")
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := prepareRepoWorkspace(context.Background(), inventory, inventory.Targets, filepath.Join(root, ".gosim", "findings"))
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.close()
	source, err := os.ReadFile(filepath.Join(workspace.Root, "routes", "routes.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), `everettRepoWrapFunc("GET /ok"`) {
		t.Fatalf("imported route was not instrumented:\n%s", source)
	}
	instrumentation, err := os.ReadFile(filepath.Join(workspace.Root, "routes", "everett_repo_instrument.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(instrumentation), `everettrepo "example.com/layout/internal/everettrepo"`) {
		t.Fatalf("route package does not share the event sink:\n%s", instrumentation)
	}
	if _, err := os.Stat(filepath.Join(workspace.Root, "internal", "everettrepo", "everett_repo.go")); err != nil {
		t.Fatalf("shared repository runtime is missing: %v", err)
	}
}

func TestRepoRewriteModuleRejectsLocalReplacement(t *testing.T) {
	root := t.TempDir()
	data := "module example.com/local\n\ngo 1.26.12\n\nrequire github.com/neria-cloud/gosim v0.9.2\n\nreplace example.com/dep => ../dep\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := repoRewriteModule(context.Background(), root); err == nil ||
		!strings.Contains(err.Error(), "unsupported local replacement") {
		t.Fatalf("local replacement was accepted: %v", err)
	}
}

func TestRunRepositoryCancellationCleansWorkspace(t *testing.T) {
	root := writeRepoTestModule(t)
	t.Chdir(root)
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		_, _ = RunRepository(ctx, RepositoryRequest{
			Pattern: "./...", Runs: 5, WallTime: time.Minute, Seeds: []int64{1},
			CampaignSeed: 1, Output: filepath.Join(root, ".gosim", "findings"), Policy: Guided,
		})
		close(done)
	}()
	sawWorkspace := false
	deadline := time.After(15 * time.Second)
	for !sawWorkspace {
		select {
		case <-deadline:
			cancel()
			t.Fatal("repository workspace never appeared")
		case <-time.After(10 * time.Millisecond):
		}
		entries, _ := os.ReadDir(temp)
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "everett-repo-") {
				sawWorkspace = true
			}
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("repository campaign did not return after cancellation")
	}
	entries, _ := os.ReadDir(temp)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "everett-repo-") {
			t.Fatalf("cancelled campaign leaked workspace %s", entry.Name())
		}
	}
}
