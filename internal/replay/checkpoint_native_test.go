//go:build !sim

package replay

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jalsol/everett/internal/testprotocol"
)

func TestCrashStateWorker(t *testing.T) {
	if testing.Short() {
		t.Skip("uses GoSim workers")
	}
	root := repoRoot(t)
	project := t.TempDir()
	t.Chdir(project)
	t.Setenv("GOWORK", "off")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	var source string
	for _, name := range []string{"go.mod", "go.sum", "gosim.json", "store_test.go", "checkpoint_test.go"} {
		data, err := os.ReadFile(filepath.Join(root, "examples", "durability", name))
		if err != nil {
			t.Fatal(err)
		}
		body := string(data)
		if name == "go.mod" {
			body = strings.Replace(body, "=> ../..", "=> "+strconv.Quote(root), 1)
		}
		if name == "store_test.go" {
			source = body
		}
		write(name, body)
	}
	write("extra_test.go", `package durability
import ("os";"testing";"errors")
func TestLimit(t *testing.T){checkStore(t,1,nil)}
func TestError(t *testing.T){checkStore(t,64,func()error{return errors.New("recovery failed")})}
func TestIsolation(t *testing.T){checkStore(t,64,func()error{
 if _,err:=os.Stat("marker");!errors.Is(err,os.ErrNotExist){return errors.New("shared recovery disk")}
 return os.WriteFile("marker",[]byte("private"),0600)
})}
`)
	build := func() *programWorker {
		t.Helper()
		suite, err := discoverTests(t.Context(), ".", "TestCrashStates")
		if err != nil {
			t.Fatal(err)
		}
		workspace, err := prepareRepoWorkspace(t.Context(), project, ".gosim/findings")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { workspace.close() })
		worker, err := suite.worker(t.Context(), workspace, ProjectTest{Package: "example.com/durability", Name: "TestCrashStates"})
		if err != nil {
			t.Fatal(err)
		}
		return worker
	}
	worker := build()
	run := func(name string) (ProgramResult, error) {
		copy := *worker
		copy.Target.Name = name
		return copy.run(t.Context(), testprotocol.WorkloadRequest{Seed: 1, InputSeed: 1, Features: worker.Identity.Features})
	}
	first, err := run("TestCrashStates")
	if err != nil {
		t.Fatal(err)
	}
	p := first.Program
	if len(p.CrashChecks) != 1 || !p.CrashChecks[0].Exhausted || p.CrashChecks[0].Checked < 2 || uint64(len(p.Evaluations)) != p.CrashChecks[0].Checked || len(programViolations(p)) != 1 {
		t.Fatalf("evidence: %+v", p)
	}
	for i, e := range p.Evaluations {
		if e.Checkpoint != 1 || e.State != uint64(i+1) {
			t.Fatalf("evaluation: %+v", e)
		}
	}
	limited, err := run("TestLimit")
	if err != nil {
		t.Fatal(err)
	}
	if checks := limited.Program.CrashChecks; len(checks) != 1 || checks[0].Exhausted || checks[0].Checked != 1 {
		t.Fatalf("limit: %+v", checks)
	}
	if _, err := run("TestError"); err == nil || !strings.Contains(err.Error(), "recovery failed") {
		t.Fatalf("callback error: %v", err)
	}
	if _, err := run("TestIsolation"); err != nil {
		t.Fatal(err)
	}
	finding := confirmProgramFinding(t.Context(), worker.run, first, programViolations(p)[0])
	if !finding.Confirmed {
		t.Fatal(finding.Diagnostic)
	}
	saved, err := saveProgramFinding(finding, t.TempDir(), 1)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := readArtifact(saved.Artifact)
	if err != nil {
		t.Fatal(err)
	}
	exact := executeProgramReplay(t.Context(), "exact", reference, worker.Identity.Features, worker.run)
	if exact.ExitCode != 1 {
		t.Fatalf("exact: %+v", exact)
	}
	write("store_test.go", strings.Replace(source, "syncBeforeAck = false", "syncBeforeAck = true", 1))
	fixed := build()
	regression := executeProgramReplay(t.Context(), "regression", reference, fixed.Identity.Features, fixed.run)
	if regression.ExitCode != 0 || regression.Artifact.Program.CrashChecks[0].Checked != 1 {
		t.Fatalf("regression: %+v", regression)
	}
}
