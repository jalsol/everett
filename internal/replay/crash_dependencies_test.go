//go:build !sim

package replay

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
)

func depWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}
func depRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCrashDependencyCampaign(t *testing.T) {
	if testing.Short() {
		t.Skip("runs GoSim workers")
	}
	root := repoRoot(t)
	fixture := filepath.Join(root, "internal/replay/testdata/crashdeps")
	project := t.TempDir()
	app := filepath.Join(project, "app")
	storage := filepath.Join(project, "storage")
	source := depRead(t, filepath.Join(fixture, "store.go.txt"))
	depWrite(t, filepath.Join(storage, "go.mod"), "module example.org/storage\ngo 1.26.12\n")
	depWrite(t, filepath.Join(storage, "store.go"), source)
	depWrite(t, filepath.Join(app, "app_test.go"), depRead(t, filepath.Join(fixture, "app_test.go.txt")))
	for _, name := range []string{"go.mod", "go.sum", "gosim.json"} {
		body := depRead(t, filepath.Join(root, "examples/durability", name))
		if name == "go.mod" {
			body = strings.Replace(body, "=> ../..", "=> "+strconv.Quote(root), 1) + "\nrequire example.org/storage v1.2.0\nreplace example.org/storage => ../storage\n"
		}
		depWrite(t, filepath.Join(app, name), body)
	}
	t.Setenv("GOWORK", "off")
	t.Chdir(app)
	r := RepositoryRequest{Pattern: ".", ProgramRequest: ProgramRequest{
		Project: ProjectTest{Name: "TestStorage"}, CampaignSeed: 1, Runs: 4, WallTime: time.Minute,
		Output: filepath.Join(app, ".gosim/findings"), Auto: &testprotocol.AutoPlan{MaxPoints: 3, MaxStates: 64},
	}}
	if _, err := RunRepository(t.Context(), r); err == nil || !strings.Contains(err.Error(), "no supported") {
		t.Fatalf("local discovery: %v", err)
	}
	r.CrashDeps = []string{"example.org/storage"}
	s, err := RunRepository(t.Context(), r)
	if err != nil || s.ExitCode != 1 || len(s.Findings) != 1 || !s.Findings[0].Confirmed {
		t.Fatalf("campaign: %v %+v", err, s)
	}
	h := s.Program.Histories
	if len(h) != 4 || len(h[0].Program.Auto.Points) != 3 {
		t.Fatal("expected discovery and three targets")
	}
	for i, op := range []string{"Write", "Sync", "Rename"} {
		p := h[i+1].Program
		point := h[0].Program.Auto.Points[i]
		if p.Auto.Plan.Target != i+1 || point.Node != "store" || point.Operation != op || !strings.HasPrefix(point.Site, "example.org/storage/store.go:") || len(p.CrashChecks) != 1 || p.CrashChecks[0].Checked == 0 {
			t.Fatalf("target %d: %+v", i+1, p)
		}
	}
	req := Request{Artifact: s.Findings[0].Artifact, Mode: "exact"}
	saved, err := readArtifact(req.Artifact)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Identity.CrashDeps) != 1 || saved.Identity.CrashDeps[0].Version != "v1.2.0" {
		t.Fatal(saved.Identity)
	}
	for range 2 {
		replay, err := ReplayProgram(t.Context(), req)
		if err != nil || replay.ExitCode != 1 || replay.Artifact == nil {
			t.Fatalf("exact: %v %+v", err, replay)
		}
		if err := verifyProgramExact(saved, *replay.Artifact); err != nil {
			t.Fatal(err)
		}
	}
	if depRead(t, filepath.Join(storage, "store.go")) != source {
		t.Fatal("original changed")
	}
	depWrite(t, filepath.Join(storage, "store.go"), strings.ReplaceAll(source, "value", "other"))
	if got, err := ReplayProgram(t.Context(), req); err != nil || got.ExitCode != 2 || !strings.Contains(got.Error, "digest changed") {
		t.Fatalf("source drift: %v %+v", err, got)
	}
}

func TestCrashDependencySelection(t *testing.T) {
	plain := programArtifact(programReplayFixture())
	plain.Identity.CrashDeps = []CrashDependency{{Path: "example.org/storage", Version: "v1.0.0"}}
	if err := plain.validate(); err == nil {
		t.Fatal("accepted dependency metadata without automatic discovery")
	}
	got, err := ParseCrashDeps("b.org/lib, a.org/lib,b.org/lib")
	if err != nil || !slices.Equal(got, []string{"a.org/lib", "b.org/lib"}) {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"", ",", "../bad", "a@v1", everettModule, gosimModulePath} {
		if _, err := ParseCrashDeps(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if compatibleProgramIdentity(Identity{CrashDeps: []CrashDependency{{Path: "a", Version: "v1.0.0"}}}, Identity{CrashDeps: []CrashDependency{{Path: "a", Version: "v1.0.1"}}}) {
		t.Fatal("accepted version drift")
	}
}

func TestDependencyRegressionMissingPrefix(t *testing.T) {
	plan := testprotocol.AutoPlan{Target: 3, MaxPoints: 3, MaxStates: 8}
	discovery := programReplayFixture()
	discovery.Identity.CrashDeps = []CrashDependency{{Path: "example.org/storage", Version: "v1.2.0"}}
	discovery.Identity.SourceDigest = "source"
	discovery.Program.Auto = &testprotocol.AutoTrace{Plan: plan, Points: []testprotocol.Mutation{
		{Node: "store", Operation: "Write", Site: "example.org/storage/store.go:1:1"},
		{Node: "store", Operation: "Sync", Site: "example.org/storage/store.go:2:1"},
		{Node: "store", Operation: "Rename", Site: "example.org/storage/store.go:3:1"},
	}}
	reference := programArtifact(discovery)
	missing := discovery.Program
	missing.Auto = &testprotocol.AutoTrace{Plan: plan, Points: []testprotocol.Mutation{
		{Node: "store", Operation: "Write", Site: "example.org/storage/store.go:1:1"},
		{Node: "store", Operation: "Sync", Site: "example.org/storage/store.go:2:1"},
	}}
	summary := executeProgramReplay(t.Context(), "regression", reference, discovery.Identity.Features,
		func(_ context.Context, request testprotocol.WorkloadRequest) (ProgramResult, error) {
			return replayResult(request, missing, "fixed-build"), nil
		})
	if summary.ExitCode != 2 {
		t.Fatalf("regression accepted missing dependency prefix: %+v", summary)
	}
}

func TestDependencyIsolation(t *testing.T) {
	src := t.TempDir()
	if err := copyDependency(src, filepath.Join(src, "copy")); err == nil {
		t.Fatal("recursive copy")
	}
	if err := copyDependency(src, t.TempDir()); err == nil {
		t.Fatal("destination collision")
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(src, "outside")); err != nil {
		t.Fatal(err)
	}
	if err := copyDependency(src, filepath.Join(t.TempDir(), "copy")); err == nil {
		t.Fatal("escaping symlink")
	}
}

func TestDependencyProxy(t *testing.T) {
	base := t.TempDir()
	proxy := filepath.Join(base, "proxy")
	cache := filepath.Join(base, "cache")
	t.Cleanup(func() {
		err := filepath.WalkDir(cache, func(path string, d os.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				return os.Chmod(path, 0755)
			}
			return err
		})
		if err != nil {
			t.Error(err)
		}
	})
	t.Setenv("GOPROXY", "file://"+proxy)
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOMODCACHE", cache)
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("GOWORK", "off")
	const source = "package lib\nimport \"os\"\nfunc Save(){os.Remove(\"file\")}\n"
	for _, path := range []string{"example.org/lib", "example.org/fork"} {
		name := filepath.Join(proxy, path, "@v", "v1.0.0")
		mod := "module " + path + "\ngo 1.22\n"
		depWrite(t, name+".mod", mod)
		depWrite(t, name+".info", `{"Version":"v1.0.0","Time":"2024-01-01T00:00:00Z"}`)
		f, err := os.Create(name + ".zip")
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		for file, body := range map[string]string{"go.mod": mod, "lib.go": source} {
			out, err := z.Create(path + "@v1.0.0/" + file)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := out.Write([]byte(body)); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	wrapper := filepath.Join(base, "wrapper")
	depWrite(t, filepath.Join(wrapper, "go.mod"), "module example.org/wrapper\ngo 1.22\nrequire example.org/lib v1.0.0\n")
	const wrap = `package wrapper
 import ("example.org/lib";"os")
 func Call(){lib.Save();os.Remove("other")}`
	depWrite(t, filepath.Join(wrapper, "wrap.go"), wrap)
	for _, path := range []string{"example.org/lib", "example.org/fork"} {
		root := t.TempDir()
		mod := "module example.org/main\ngo 1.22\nrequire example.org/wrapper v1.0.0\nreplace example.org/wrapper => " + wrapper + "\n"
		if path == "example.org/fork" {
			mod += "replace example.org/lib v1.0.0 => example.org/fork v1.0.0\n"
		}
		depWrite(t, filepath.Join(root, "go.mod"), mod)
		depWrite(t, filepath.Join(root, "main.go"), "package app\nimport \"os\"\nfunc Local(){os.Remove(\"local\")}")
		depWrite(t, filepath.Join(root, "main_test.go"), "package app\nimport _ \"example.org/wrapper\"")
		w := repoWorkspace{Root: root, Env: os.Environ(), original: root}
		if err := w.instrument(t.Context(), ".", "example.org/lib"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(depRead(t, filepath.Join(depRoot(root, "example.org/lib"), "lib.go")), "example.org/lib/lib.go:") || strings.Count(depRead(t, filepath.Join(root, "main.go")), "everettCrashPoint.Remove") != 1 {
			t.Fatal("missing or duplicate site")
		}
		wrapperSource := depRead(t, filepath.Join(wrapper, "wrap.go"))
		if wrapperSource != wrap || strings.Contains(wrapperSource, "everettCrashPoint") {
			t.Fatal("unselected wrapper was modified or instrumented")
		}
		if _, err := os.Stat(depRoot(root, "example.org/wrapper")); !os.IsNotExist(err) {
			t.Fatal("unselected wrapper was copied")
		}
		if depRead(t, filepath.Join(cache, path+"@v1.0.0/lib.go")) != source {
			t.Fatal("modified original")
		}
		w.close()
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatal("copy not cleaned up")
		}
	}
}

func TestUnavailableDependency(t *testing.T) {
	root := t.TempDir()
	depWrite(t, filepath.Join(root, "go.mod"), "module example.org/main\ngo 1.22\n")
	depWrite(t, filepath.Join(root, "main.go"), "package app")
	w := repoWorkspace{Root: root, Env: repoEnvironment(), original: root}
	if err := w.instrument(t.Context(), ".", "example.org/absent"); err == nil || !strings.Contains(err.Error(), "example.org/absent") {
		t.Fatal(err)
	}
}
