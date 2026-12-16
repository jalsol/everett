//go:build !sim

package replay

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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
	write(filepath.Join(root, "product", "product_test.go"), "package product\n\nimport (\n\t\"testing\"\n\t\"github.com/jalsol/everett/scenario\"\n)\n\nfunc TestProduct(t *testing.T) {\n\t_ = scenario.Property{}\n\tif Value() != 1 { t.Fatal(\"unexpected value\") }\n}\n")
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
