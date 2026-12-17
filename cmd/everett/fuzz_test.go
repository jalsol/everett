package main

import (
	"os"
	"os/exec"
	"path/filepath"

	"strconv"
	"strings"
	"testing"

	"github.com/jalsol/everett/scenario"
)

func TestFuzzArgumentValidation(t *testing.T) {
	for _, args := range [][]string{
		{"fuzz"},
		{"fuzz", "--test", "TestX", "--crash-deps", "example.org/storage"},
		{"fuzz", "--test", "TestX", "--crash-points", "auto", "--crash-deps", "a,,b"},
		{"fuzz", "--test", "TestX"},
		{"fuzz", "--test", "TestX", "--runs", "0"},
		{"fuzz", "--test", "TestX", "--crash-points", "auto", "--runs", "1"},
		{"fuzz", "--test", "TestX", "--max-crash-states", "10"},
		{"fuzz", "--test", "TestX", "--crash-points", "auto", "--fault-profile", "x"},
		{"fuzz", "--test", "TestX", "--crash-points", "auto", "--max-crash-points", "0"},
		{"fuzz", "--test", "TestX", "--wall", "0s"},
		{"fuzz", "--test", "TestX", "--seeds", "bad"},
		{"fuzz", "--test", "TestX", "--seeds", "3-1"},
		{"fuzz", "--test", "TestX", "--format", "yaml"},
		{"fuzz", "--test", "TestX", "--policy", "random"},
	} {
		summary, _ := dispatch(args)
		if summary.ExitCode != 2 || summary.Error == "" {
			t.Fatalf("%v: expected invalid fuzz invocation, got %+v", args, summary)
		}
	}
}

func TestFuzzExternalProgram(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	t.Chdir(project)
	t.Setenv("GOWORK", "off")
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/fuzz\n\ngo 1.26.12\n\nrequire (\n\tgithub.com/jalsol/everett v0.0.0\n\tgithub.com/neria-cloud/gosim v0.9.2\n)\n\nrequire (\n\tgithub.com/dave/dst v0.27.3 // indirect\n\tgithub.com/google/go-cmp v0.6.0 // indirect\n\tgithub.com/mattn/go-isatty v0.0.20 // indirect\n\tgithub.com/mattn/go-sqlite3 v1.14.24 // indirect\n\tgolang.org/x/mod v0.22.0 // indirect\n\tgolang.org/x/sync v0.9.0 // indirect\n\tgolang.org/x/sys v0.27.0 // indirect\n\tgolang.org/x/tools v0.27.0 // indirect\n\tmvdan.cc/gofumpt v0.7.0 // indirect\n)\n\nreplace github.com/jalsol/everett => "+strconv.Quote(root)+"\n\ntool github.com/neria-cloud/gosim/cmd/gosim\n")
	if data, err := os.ReadFile(filepath.Join(root, "go.sum")); err == nil {
		write("go.sum", string(data))
	}
	write("gosim.json", "{\"schema\":2,\"features\":[\"rt\"],\"simulation_os\":\"linux\"}\n")
	write("product/product.go", "package product\n\nfunc Value() int { return 1 }\n\nfunc Valid(value int) bool { return value == 1 }\n")
	write("product/product_test.go", `package product

import (
	"context"
	"fmt"
	"testing"

	"github.com/jalsol/everett/scenario"
)

func TestProduct(t *testing.T){ exercise(t) }
func exercise(t *testing.T) {
	scenario.RunWorkload(t, scenario.Workload{
		Properties: []scenario.Property{{ID: "value", Kind: scenario.Always}},
		Run: func(_ context.Context, ctx *scenario.WorkloadContext) error {
			ctx.Int(1, 5)
			ctx.Always("value", Value() == 1)
			return nil
		},
	})
}

func TestOrdinary(t *testing.T){if Value()!=1{t.Fatal("unexpected value")}}
func TestViolation(t *testing.T) {
	scenario.RunWorkload(t, scenario.Workload{
		Properties: []scenario.Property{{ID: "value", Kind: scenario.Always}},
		Run: func(_ context.Context, ctx *scenario.WorkloadContext) error {
			value := ctx.Int(1, 4)
			ctx.Always("value", Valid(value), fmt.Sprintf("value %d", value))
			return nil
		},
	})
}

func TestIncomplete(t *testing.T) {
	scenario.RunWorkload(t, scenario.Workload{
		Properties: []scenario.Property{{ID: "sometimes", Kind: scenario.Sometimes}},
		Run: func(_ context.Context, ctx *scenario.WorkloadContext) error {
			ctx.Sometimes("sometimes", false)
			return nil
		},
	})
}
`)
	nativeTest := func() {
		t.Helper()
		cmd := exec.Command("go", "test", "./...")
		cmd.Dir = project
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("plain go test: %v\n%s", err, output)
		}
	}
	nativeTest()
	summary, _ := dispatch([]string{"fuzz", "--test", "TestProduct", "--package", "./product",
		"--seeds", "1", "--runs", "1", "--wall", "10s", "--output", filepath.Join(project, ".gosim", "findings")})
	if summary.ExitCode != 0 || summary.Program == nil || summary.Program.Runs != 1 ||
		len(summary.Program.Histories) != 1 || summary.Program.Histories[0].Error != "" ||
		summary.Program.Project.Package != "example.com/fuzz/product" {
		t.Fatalf("fuzz campaign: %+v program: %+v", summary, summary.Program)
	}
	if got := len(summary.Program.Histories[0].Decisions); got != 1 {
		t.Fatalf("campaign decisions = %d, want 1", got)
	}
	if !strings.Contains(renderExploration(summary, ".gosim/everett", false), "Program: TestProduct") {
		t.Fatal("text report does not identify the program")
	}

	mixed, _ := dispatch([]string{"fuzz", "./...", "--runs", "8", "--seeds", "4-5"})
	if mixed.ExitCode != 1 || len(mixed.Repository.Targets) != 4 {
		t.Fatal(renderExploration(mixed, "everett", true))
	}
	for _, tr := range mixed.Repository.Targets {
		if tr.Project.Name != "TestOrdinary" && tr.Project.Name != "TestProduct" {
			continue
		}
		if tr.Runs < 2 || tr.Histories[0].Seed != 4 || tr.Histories[1].Seed != 5 {
			t.Fatalf("seed rotation: %+v", tr)
		}
		for _, h := range tr.Histories {
			if (len(h.Decisions) > 0) != (tr.Project.Name == "TestProduct") {
				t.Fatalf("shared inputs: %+v", h)
			}
		}
	}
	// The mixed report must retain enough evidence to replay the workload on its own.
	violation := mixed
	if violation.ExitCode != 1 || len(violation.Findings) < 1 || !violation.Findings[0].Confirmed {
		t.Fatalf("violation campaign: %+v", violation)
	}
	for _, finding := range violation.Findings {
		if !finding.Confirmed {
			t.Fatalf("unconfirmed finding: %+v", finding)
		}
	}
	if len(violation.Findings[0].Replay) != 5 || violation.Findings[0].Replay[0] != "everett" ||
		violation.Findings[0].Replay[3] != "exact" {
		t.Fatalf("replay command: %+v", violation.Findings[0].Replay)
	}
	text := renderExploration(violation, ".gosim/everett", false)
	if !strings.Contains(text, "Confirmed violation of value") || !strings.Contains(text, "Replay:") ||
		!strings.Contains(text, "--mode exact") {
		t.Fatalf("text report lacks the replay command:\n%s", text)
	}
	artifact := violation.Findings[0].Artifact
	inspected, _ := dispatch([]string{"inspect", artifact})
	if inspected.Artifact == nil || inspected.Artifact.Program == nil ||
		inspected.Artifact.Program.Seed < 4 || inspected.Artifact.Program.Seed > 5 ||
		len(inspected.Artifact.Program.Decisions) != 1 {
		t.Fatalf("program inspect: %+v artifact: %+v", inspected, inspected.Artifact)
	}
	replayed, _ := dispatch([]string{"replay", "--mode", "exact", artifact})
	if replayed.ExitCode != 1 || replayed.Artifact == nil || replayed.Artifact.Program == nil {
		t.Fatalf("program exact replay: %+v", replayed)
	}

	incomplete := mixed.Repository.Targets[0]
	if incomplete.Project.Name != "TestIncomplete" || incomplete.Status != "incomplete" || !strings.Contains(incomplete.Reason, "required property") {
		t.Fatalf("incomplete campaign: %+v", incomplete)
	}
	write("product/product.go", "package product\n\nfunc Value() int { return 1 }\n\nfunc Valid(value int) bool { return true }\n")
	nativeTest()
	changed, _ := dispatch([]string{"replay", "--mode", "exact", artifact})
	if changed.ExitCode != 2 {
		t.Fatalf("exact replay accepted a fixed build: %+v", changed)
	}
	regression, _ := dispatch([]string{"replay", "--mode", "regression", artifact})
	if regression.ExitCode != 0 || regression.Artifact == nil || regression.Artifact.Program == nil ||
		len(regression.Verdicts) != 1 || regression.Verdicts[0].Name != "value" ||
		regression.Verdicts[0].Property == nil || regression.Verdicts[0].Property.Status != scenario.Satisfied {
		t.Fatalf("program regression replay: %+v", regression)
	}
}
