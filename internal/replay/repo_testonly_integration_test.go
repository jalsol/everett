//go:build !sim

package replay

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestRepositoryTestOnlyPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a GoSim worker")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "only"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/testonly\n\ngo 1.26.12\n\nrequire github.com/neria-cloud/gosim v0.9.2\n\ntool github.com/neria-cloud/gosim/cmd/gosim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "only", "only_test.go"), []byte(`package only

import "testing"

func TestOnly(t *testing.T) {
	t.Cleanup(func() {})
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	summary, err := RunRepository(context.Background(), RepositoryRequest{
		Pattern: "./only", Runs: 3, WallTime: 120 * time.Second,
		CampaignSeed: 1, Output: filepath.Join(root, ".gosim", "findings"), Policy: Guided,
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.ExitCode != 0 || len(summary.Repository.Targets) != 1 ||
		summary.Repository.Targets[0].Origin != RepoTest ||
		!slices.Equal(summary.Repository.Targets[0].Seeds, []int64{1, 2, 3}) ||
		summary.Repository.Targets[0].Status != "completed" {
		t.Fatalf("test-only package: %+v", summary)
	}
}
