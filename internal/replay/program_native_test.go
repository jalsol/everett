//go:build !sim

package replay

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/jalsol/everett/internal/testprotocol"
)

func writeProgramModule(t *testing.T, root string) {
	t.Helper()
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "go.mod"), "module example.com/program\n\ngo 1.26.12\n\nrequire (\n\tgithub.com/jalsol/everett v0.0.0\n\tgithub.com/neria-cloud/gosim v0.9.2\n)\n\nrequire (\n\tgithub.com/dave/dst v0.27.3 // indirect\n\tgithub.com/google/go-cmp v0.6.0 // indirect\n\tgithub.com/mattn/go-isatty v0.0.20 // indirect\n\tgithub.com/mattn/go-sqlite3 v1.14.24 // indirect\n\tgolang.org/x/mod v0.22.0 // indirect\n\tgolang.org/x/sync v0.9.0 // indirect\n\tgolang.org/x/sys v0.27.0 // indirect\n\tgolang.org/x/tools v0.27.0 // indirect\n\tmvdan.cc/gofumpt v0.7.0 // indirect\n)\n\nreplace github.com/jalsol/everett => "+strconv.Quote(repoRoot(t))+"\n\ntool github.com/neria-cloud/gosim/cmd/gosim\n")
	if data, err := os.ReadFile(filepath.Join(repoRoot(t), "go.sum")); err == nil {
		write(filepath.Join(root, "go.sum"), string(data))
	}
	write(filepath.Join(root, "gosim.json"), "{\"schema\":2,\"features\":[\"rt\"],\"simulation_os\":\"linux\"}\n")
	write(filepath.Join(root, "product", "product.go"), "package product\n\nfunc Value() int { return 1 }\n")
	write(filepath.Join(root, "product", "product_test.go"), `package product

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/jalsol/everett/scenario"
)

func workload() scenario.Workload {
	return scenario.Workload{
		Properties: []scenario.Property{{ID: "value", Kind: scenario.Always}},
		Run: func(_ context.Context, ctx *scenario.WorkloadContext) error {
			if Value() != 1 {
				return fmt.Errorf("unexpected value %d", Value())
			}
			ctx.SetupComplete()
			ctx.Event("started", map[string]string{"product": "1"})
			ctx.Int(1, 10)
			ctx.Choice([]string{"left", "right"})
			ctx.Bytes(4)
			ctx.Coverage("value-read")
			ctx.GuidanceNumber("seed-random", float64(rand.IntN(1000000)), scenario.Higher)
			ctx.AddFaultHook("sample-hook", func() error { return nil })
			time.Sleep(30 * time.Millisecond)
			ctx.PauseFaults()
			time.Sleep(20 * time.Millisecond)
			ctx.ResumeFaults()
			ctx.Always("value", true)
			return nil
		},
	}
}

func TestProduct(t *testing.T) {
	scenario.RunWorkload(t, workload())
}

func TestTimeout(t *testing.T) {
	scenario.RunWorkload(t, scenario.Workload{
		Properties: []scenario.Property{{ID: "timeout", Kind: scenario.Always}},
		Run: func(ctx context.Context, _ *scenario.WorkloadContext) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(5 * time.Second):
			}
			return nil
		},
	})
}

func TestNoFrame(t *testing.T) {
	t.Log("does not call RunWorkload")
}

func TestViolation(t *testing.T) {
	scenario.RunWorkload(t, scenario.Workload{
		Properties: []scenario.Property{{ID: "violated", Kind: scenario.Always}},
		Run: func(_ context.Context, ctx *scenario.WorkloadContext) error {
			ctx.Always("violated", false, "intentional violation")
			return nil
		},
	})
}

func TestHookFailure(t *testing.T) {
	scenario.RunWorkload(t, scenario.Workload{
		Properties: []scenario.Property{{ID: "hook", Kind: scenario.Always}},
		Run: func(_ context.Context, ctx *scenario.WorkloadContext) error {
			ctx.AddFaultHook("broken", func() error { return fmt.Errorf("broken hook") })
			time.Sleep(50 * time.Millisecond)
			return nil
		},
	})
}
`)

}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestPrepareExternalProgramWorker(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a GoSim worker")
	}
	root := t.TempDir()
	writeProgramModule(t, root)
	t.Chdir(root)
	t.Setenv("GOWORK", "off")
	worker, err := prepareProgramWorker(t.Context(), ProjectTest{Package: "./product", Name: "TestProduct"})
	if err != nil {
		t.Fatal(err)
	}
	if worker.Target.Package != "example.com/program/product" || worker.Digest == "" ||
		!slicesEqual(worker.Identity.Features, []string{"rt"}) || worker.Binary == "" {
		t.Fatalf("worker: %+v", worker)
	}
	if _, err := os.Stat(worker.Binary); err != nil {
		t.Fatalf("worker binary: %v", err)
	}
}

func slicesEqual(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func TestProgramWorkerSetupErrors(t *testing.T) {
	root := t.TempDir()
	writeProgramModule(t, root)
	t.Chdir(root)
	t.Setenv("GOWORK", "off")

	if _, err := prepareProgramWorker(t.Context(), ProjectTest{Package: "./product", Name: "TestMissing"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing test error: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "gosim.json"), []byte(`{"schema":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareProgramWorker(t.Context(), ProjectTest{Package: "./product", Name: "TestProduct"}); err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatalf("invalid config error: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "gosim.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareProgramWorker(t.Context(), ProjectTest{Package: "./product", Name: "TestProduct"}); err == nil || !strings.Contains(err.Error(), "gosim.json") {
		t.Fatalf("missing config error: %v", err)
	}
	path := filepath.Join(root, "go.mod")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	withoutTool := strings.Replace(string(data), "\ntool github.com/neria-cloud/gosim/cmd/gosim\n", "\n", 1)
	if err := os.WriteFile(path, []byte(withoutTool), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareProgramWorker(t.Context(), ProjectTest{Package: "./product", Name: "TestProduct"}); err == nil || !strings.Contains(err.Error(), "tool github.com/neria-cloud/gosim/cmd/gosim") {
		t.Fatalf("missing tool error: %v", err)
	}
}

func TestRunProgramWorker(t *testing.T) {
	if testing.Short() {
		t.Skip("runs GoSim workers")
	}
	root := t.TempDir()
	writeProgramModule(t, root)
	t.Chdir(root)
	t.Setenv("GOWORK", "off")
	worker, err := prepareProgramWorker(t.Context(), ProjectTest{Package: "./product", Name: "TestProduct"})
	if err != nil {
		t.Fatal(err)
	}
	run := func(testName string, seed int64) (ProgramResult, error) {
		targetWorker := worker
		if testName != worker.Target.Name {
			targetWorker, err = prepareProgramWorker(t.Context(), ProjectTest{Package: "./product", Name: testName})
			if err != nil {
				t.Fatal(err)
			}
		}
		request := testprotocol.WorkloadRequest{
			Version: testprotocol.WorkloadVersion, Test: testName, Seed: seed,
			InputSeed: 7, Mode: testprotocol.ModeSearch,
		}
		return targetWorker.run(t.Context(), request)
	}
	first, err := run("TestProduct", 1)
	if err != nil {
		t.Fatal(err)
	}
	if first.Identity.Seed != 1 || first.Identity.BuildDigest == "" ||
		first.Identity.Toolchain == "" || len(first.Identity.Features) == 0 ||
		first.Identity.ReplayRevision == "" || first.Program.Checksum == "" {
		t.Fatalf("program identity: %+v", first.Identity)
	}
	if len(first.Program.Decisions) != 3 || len(first.Program.Evaluations) != 1 ||
		len(first.Program.Events) != 2 || len(first.Program.Coverage) != 1 ||
		len(first.Program.Guidance) != 1 || len(first.Program.Properties) != 1 {
		t.Fatalf("program evidence: %+v", first.Program)
	}
	second, err := run("TestProduct", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Program, second.Program) || !reflect.DeepEqual(first.Identity, second.Identity) {
		t.Fatalf("same seed changed evidence:\n%+v\n%+v", first.Program, second.Program)
	}
	seen := make(map[float64]bool)
	for seed := int64(1); seed <= 5; seed++ {
		result, err := run("TestProduct", seed)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Program.Guidance) == 1 {
			seen[result.Program.Guidance[0].Number] = true
		}
	}
	if len(seen) < 2 {
		t.Fatalf("different simulation seeds did not vary application randomness: %v", seen)
	}
	violated, err := run("TestViolation", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(violated.Program.Evaluations) != 1 || violated.Program.Evaluations[0].Condition ||
		violated.Program.Checksum == "" {
		t.Fatalf("violation evidence: %+v", violated.Program)
	}
	if _, err := run("TestTimeout", 1); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("timeout should be incomplete: %v", err)
	}
	if _, err := run("TestNoFrame", 1); err == nil || !strings.Contains(err.Error(), "missing workload response frame") {
		t.Fatalf("missing frame should be incomplete: %v", err)
	}
	hookProfile := testprotocol.FaultProfile{
		Version: testprotocol.FaultProfileVersion,
		Classes: []testprotocol.FaultClass{{Class: testprotocol.FaultHook, Rate: 1}},
	}
	request := testprotocol.WorkloadRequest{
		Version: testprotocol.WorkloadVersion, Test: "TestProduct", Seed: 4,
		InputSeed: 7, Mode: testprotocol.ModeSearch,
		Features: worker.Identity.Features, FaultProfile: &hookProfile,
	}
	injected, err := worker.run(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if len(injected.Program.Faults) == 0 || len(injected.Program.Pauses) == 0 {
		t.Fatalf("hook and pause evidence: faults=%+v pauses=%+v", injected.Program.Faults, injected.Program.Pauses)
	}
	hookWorker, err := prepareProgramWorker(t.Context(), ProjectTest{Package: "./product", Name: "TestHookFailure"})
	if err != nil {
		t.Fatal(err)
	}
	request.Test = "TestHookFailure"
	if _, err := hookWorker.run(t.Context(), request); err == nil || !strings.Contains(err.Error(), "fault hook") {
		t.Fatalf("hook failure should be incomplete: %v", err)
	}
}
