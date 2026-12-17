//go:build !sim

package replay

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
)

func TestAutoCrashCampaign(t *testing.T) {
	if testing.Short() {
		t.Skip("runs GoSim workers")
	}
	root := repoRoot(t)
	project := t.TempDir()
	t.Setenv("GOWORK", "off")
	t.Chdir(project)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	var source string
	for _, name := range []string{"go.mod", "go.sum", "gosim.json", "auto_test.go"} {
		data, err := os.ReadFile(filepath.Join(root, "examples", "durability", name))
		if err != nil {
			t.Fatal(err)
		}
		body := string(data)
		if name == "go.mod" {
			body = strings.Replace(body, "=> ../..", "=> "+strconv.Quote(root), 1)
		}
		if name == "auto_test.go" {
			source = body
		}
		write(name, body)
	}
	summary, err := RunRepository(t.Context(), RepositoryRequest{Pattern: ".", ProgramRequest: ProgramRequest{
		Project: ProjectTest{Name: "TestAutomaticRecovery"}, CampaignSeed: 1, Runs: 4, WallTime: time.Minute,
		Output: filepath.Join(project, ".gosim", "findings"), Auto: &testprotocol.AutoPlan{MaxPoints: 3, MaxStates: 64},
	}})
	if err != nil || summary.ExitCode != 1 || len(summary.Findings) != 1 || !summary.Findings[0].Confirmed {
		t.Fatalf("campaign: %v %+v %+v", err, summary, summary.Program)
	}
	h := summary.Program.Histories
	if len(h) != 4 || !h[0].Program.Auto.Truncated {
		t.Fatalf("discovery: %+v", h)
	}
	for i, op := range []string{"Create", "WriteString", "WriteFile"} {
		p := h[i+1].Program
		if p.Seed != h[0].Seed || p.Auto.Plan.Target != i+1 || p.Auto.Points[i].Operation != op || len(p.CrashChecks) != 1 || p.CrashChecks[0].Checked == 0 {
			t.Fatalf("point %d: %+v", i+1, p)
		}
	}
	request := Request{Artifact: summary.Findings[0].Artifact, Mode: "exact"}
	exact, err := ReplayProgram(t.Context(), request)
	if err != nil || exact.ExitCode != 1 {
		t.Fatalf("exact: %v %+v", err, exact)
	}
	if data, err := os.ReadFile("auto_test.go"); err != nil || string(data) != source {
		t.Fatal("instrumentation changed original source")
	}
	write("auto_test.go", strings.Replace(source, "acknowledgeEarly = true", "acknowledgeEarly = false", 1))
	request.Mode = "regression"
	regression, err := ReplayProgram(t.Context(), request)
	if err != nil || regression.ExitCode != 0 {
		t.Fatalf("regression: %v %+v", err, regression)
	}
}

func TestAutomaticPrefix(t *testing.T) {
	opts := ProgramRequest{Auto: &testprotocol.AutoPlan{MaxPoints: 2, MaxStates: 1}, Seeds: []int64{7, 11}}
	var search crashSearch
	req := testprotocol.WorkloadRequest{}
	search.prepare(&req, opts)
	p := ProgramRun{Seed: req.Seed, InputSeed: 5, Decisions: []testprotocol.Decision{{Kind: "int", Int: 2}},
		Auto: &testprotocol.AutoTrace{Plan: *req.Auto, Points: []testprotocol.Mutation{{Node: "db", Site: "a", Operation: "Write"}, {Node: "db", Site: "a", Operation: "Write"}}}}
	if err := search.accept(&p); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		search.prepare(&req, opts)
		if req.Auto.Target != i || req.Seed != 7 || req.InputSeed != 5 || !reflect.DeepEqual(req.Decisions, p.Decisions) {
			t.Fatalf("request %d: %+v", i, req)
		}
		current := ProgramRun{Auto: &testprotocol.AutoTrace{Plan: *req.Auto, Points: p.Auto.Points[:i]}}
		if err := search.accept(&current); err != nil {
			t.Fatal(err)
		}
	}
	search.prepare(&req, opts)
	if req.Auto.Target != 0 || req.Seed != 11 {
		t.Fatalf("next discovery: %+v", req)
	}
	if err := search.accept(&p); err != nil {
		t.Fatal(err)
	}
	if err := search.accept(&ProgramRun{Auto: &testprotocol.AutoTrace{Points: []testprotocol.Mutation{{Node: "other"}}}}); err == nil {
		t.Fatal("accepted divergent trace")
	}
}

func TestInstrumentTypedCalls(t *testing.T) {
	root := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/source\n\ngo 1.26.0\n")
	write("calls.go", `package source
import disk "os"
type other struct{}
func(other) Sync() error {return nil}
func run(f *disk.File,o other){
 everettCrashPoint:=o
 defer f.Sync()
 go disk.Remove("unused")
 _=everettCrashPoint.Sync()
 _,_=f.Write([]byte("x"))
}
`)
	w := repoWorkspace{Root: root, Env: repoEnvironment()}
	if err := w.instrument(t.Context(), "."); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "calls.go"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if strings.Count(s, "everettCrashPoint_.") != 3 || !strings.Contains(s, "defer everettCrashPoint_.Sync") || !strings.Contains(s, "go everettCrashPoint_.Remove") || !strings.Contains(s, "everettCrashPoint.Sync()") {
		t.Fatal(s)
	}
}

func TestAutoReplayPointIdentity(t *testing.T) {
	a := &testprotocol.AutoTrace{Plan: testprotocol.AutoPlan{Target: 1, MaxPoints: 1, MaxStates: 1}, Points: []testprotocol.Mutation{{Node: "db", Operation: "Sync", Site: "db.go:1:1"}}}
	b := &testprotocol.AutoTrace{Plan: a.Plan, Points: []testprotocol.Mutation{{Node: "db", Operation: "Sync", Site: "db.go:10:1"}}}
	if !sameAutoTarget(a, b) {
		t.Fatal("regression rejected moved line")
	}
	b.Points[0].Operation = "Rename"
	if sameAutoTarget(a, b) || sameAutoTarget(a, nil) {
		t.Fatal("regression accepted changed point")
	}
}
