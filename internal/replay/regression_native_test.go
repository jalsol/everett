//go:build !sim

package replay

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

const regressionInput = "EVERETT_REGRESSION_INPUT"

func TestCrossBuildReplay(t *testing.T) {
	original, err := new(adapter).run(t, referenceScenario(), 1)
	if err != nil {
		t.Fatal(err)
	}
	checkFinal(t, original, nil, false)
	evidence, err := original.encode()
	if err != nil {
		t.Fatal(err)
	}
	inputPath := filepath.Join(t.TempDir(), "reference.json")
	if err := os.WriteFile(inputPath, evidence, 0o600); err != nil {
		t.Fatal(err)
	}

	checkout := t.TempDir()
	pkgDir := filepath.Join(checkout, "internal", "replay")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	copyInput := func(src, dest string) {
		t.Helper()
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if src == "collector.go" {
			bug := []byte("c.pending = nil")
			if bytes.Count(data, bug) != 1 {
				t.Fatal("collector fix could not be applied")
			}
			data = bytes.Replace(data, bug, []byte("c.pending = slices.DeleteFunc(c.pending, func(record string) bool { return slices.Contains(batch, record) })"), 1)
			data = bytes.Replace(data, []byte("package replay"), []byte("package replay\n\nimport \"slices\""), 1)
		}
		if err := os.WriteFile(dest, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"go.mod", "go.sum", "gosim.json"} {
		copyInput(filepath.Join("..", "..", name), filepath.Join(checkout, name))
	}
	for _, dir := range []string{"scenario", filepath.Join("internal", "testprotocol"), filepath.Join("internal", "replay", "collectorscenario"), filepath.Join("examples", "collector")} {
		if err := os.CopyFS(filepath.Join(checkout, dir), os.DirFS(filepath.Join("..", "..", dir))); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		copyInput(name, filepath.Join(pkgDir, name))
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), filepath.Join(runtime.GOROOT(), "bin", "go"), args...)
		cmd.Dir = checkout
		cmd.Env = append(os.Environ(), regressionInput+"="+inputPath)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go %v: %v\n%s", args, err, out)
		}
		t.Logf("%s", out)
	}
	run("tool", "gosim", "build-tests", "./internal/replay")
	run("test", "-ldflags=-checklinkname=0", "./internal/replay", "-run", "^TestCorrectedWorkerReplay$", "-v")
}

func TestCorrectedWorkerReplay(t *testing.T) {
	input := os.Getenv(regressionInput)
	if input == "" {
		t.Skip("requires the rebuilt collector from TestCrossBuildReplay")
	}
	data, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	original, err := decodeArtifact(data)
	if err != nil {
		t.Fatal(err)
	}
	current, err := new(adapter).run(t, original.Scenario, original.Identity.Seed)
	if err != nil {
		t.Fatal(err)
	}
	if original.Identity.BuildDigest == current.Identity.BuildDigest {
		t.Fatal("fixed source did not change the worker build identity")
	}
	if err := verifyExact(original, current); !errors.Is(err, errIncompatible) {
		t.Fatalf("exact mode returned %v", err)
	}
	verdicts, err := verifyRegression(original, current)
	if err != nil || len(verdicts) != 1 ||
		verdicts[0] != (Verdict{Name: preservationCheck, Exercised: true, Passed: true}) {
		t.Fatalf("regression mode returned %+v, %v", verdicts, err)
	}
	checkFinal(t, current, []string{"B"}, true)
	after, err := original.encode()
	if err != nil || !bytes.Equal(after, data) {
		t.Fatalf("original evidence changed: %v", err)
	}
	t.Logf("original build %s, corrected build %s", original.Identity.BuildDigest, current.Identity.BuildDigest)
}
