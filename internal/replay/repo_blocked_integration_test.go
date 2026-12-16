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

func writeRepoBlockedModule(t *testing.T) string {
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
	write(filepath.Join(root, "go.mod"), "module example.com/blocked\n\ngo 1.26.12\n\nrequire github.com/neria-cloud/gosim v0.9.2\n\ntool github.com/neria-cloud/gosim/cmd/gosim\n")
	write(filepath.Join(root, "main.go"), `package main

import "log"

func main() {
	log.Fatal("missing database")
}
`)
	return root
}

func TestRepositoryBlockedStartup(t *testing.T) {
	if testing.Short() {
		t.Skip("builds GoSim workers")
	}
	root := writeRepoBlockedModule(t)
	t.Chdir(root)
	summary, err := RunRepository(context.Background(), RepositoryRequest{
		Pattern: "./...", Runs: 2, WallTime: 120 * time.Second, Seeds: []int64{1},
		CampaignSeed: 1, Output: filepath.Join(root, ".gosim", "findings"), Policy: Guided,
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.ExitCode != 2 {
		t.Fatalf("blocked app should be incomplete: %+v", summary)
	}
	if len(summary.Repository.Targets) == 0 || summary.Repository.Targets[0].Status != "blocked" ||
		!strings.Contains(summary.Repository.Targets[0].Reason, "missing database") {
		t.Fatalf("blocked status missing: %+v", summary.Repository.Targets)
	}
}
