//go:build !sim

package replay

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDisposablePreparation(t *testing.T) {
	root, tmp := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", tmp)
	const mod = "module example.org/check\n\ngo 1.26.0\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(mod), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := prepareRepoWorkspace(ctx, root, ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
		t.Fatalf("temporary files: %v %v", files, err)
	}
	if err := os.Symlink(tmp, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareRepoWorkspace(t.Context(), root, ""); err == nil {
		t.Fatal("copied escaping symlink")
	}
	if data, err := os.ReadFile(filepath.Join(root, "go.mod")); err != nil || string(data) != mod {
		t.Fatal("original module changed")
	}
}
