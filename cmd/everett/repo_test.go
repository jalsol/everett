package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeCLIModule(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/cli\n\ngo 1.26.12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	main := `package main

import "net/http"

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {})
	http.ListenAndServe(":8080", mux)
}
`
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(main), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestDiscoverAcceptsFlagsOnEitherSide(t *testing.T) {
	root := writeCLIModule(t)
	t.Chdir(root)
	for _, args := range [][]string{
		{"discover", "./...", "--format", "text"},
		{"discover", "--format", "text", "./..."},
	} {
		summary, _ := dispatch(args)
		if summary.ExitCode != 0 || summary.Repository == nil || !summary.Repository.DiscoverOnly {
			t.Fatalf("%v: discover failed: %+v", args, summary)
		}
		if len(summary.Repository.Targets) != 1 || summary.Repository.Targets[0].Origin != "application" {
			t.Fatalf("%v: targets: %+v", args, summary.Repository.Targets)
		}
		text := renderExploration(summary, "everett", false)
		if !strings.Contains(text, "Repository discovery") || !strings.Contains(text, "GET /orders/{id}") {
			t.Fatalf("%v: text report:\n%s", args, text)
		}
	}
}

func TestDiscoverRejectsSelectorsAndMissingPattern(t *testing.T) {
	for _, args := range [][]string{
		{"discover"},
		{"discover", "--test", "TestX", "./..."},
		{"discover", "./...", "./..."},
	} {
		summary, _ := dispatch(args)
		if summary.ExitCode != 2 || summary.Error == "" {
			t.Fatalf("%v: expected invalid discover invocation: %+v", args, summary)
		}
	}
}

func TestFuzzMixedSelectorsAndFlagPlacement(t *testing.T) {
	for _, args := range [][]string{
		{"fuzz", "./...", "--test", "TestX"},
		{"fuzz", "--test", "TestX", "./..."},
		{"fuzz", "./...", "--package", "./p"},
	} {
		summary, _ := dispatch(args)
		if summary.ExitCode != 2 || !strings.Contains(summary.Error, "either") && !strings.Contains(summary.Error, "without --package") {
			t.Fatalf("%v: expected selector ambiguity: %+v", args, summary)
		}
	}
	for _, args := range [][]string{
		{"fuzz", "./...", "--runs", "0"},
		{"fuzz", "--runs", "0", "./..."},
		{"fuzz", "./...", "--wall", "0s"},
		{"fuzz", "./...", "--policy", "random"},
		{"fuzz", "./...", "--format", "yaml"},
		{"fuzz", "./...", "--test", "TestX"},
	} {
		summary, _ := dispatch(args)
		if summary.ExitCode != 2 || summary.Error == "" {
			t.Fatalf("%v: expected invalid fuzz invocation: %+v", args, summary)
		}
	}
}

func TestRepositoryFuzzUsesIndependentDefaultBudgets(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/empty\n\ngo 1.26.12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "empty.go"), []byte("package empty\n\nvar Value = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	if repositoryDefaultRuns <= defaultRuns || repositoryDefaultWall <= defaultWall {
		t.Fatal("repository defaults must be larger than named-test defaults")
	}
	for _, test := range []struct {
		args  []string
		want  int
		seeds []int64
	}{
		{args: []string{"fuzz", "./..."}, want: repositoryDefaultRuns},
		{args: []string{"fuzz", "./...", "--runs", "7", "--seeds", "3,9"}, want: 7, seeds: []int64{3, 9}},
	} {
		summary, _ := dispatch(test.args)
		if summary.Repository == nil || summary.Repository.Budget != test.want || !slices.Equal(summary.Repository.Seeds, test.seeds) {
			t.Fatalf("%v: budget = %+v, want %d", test.args, summary.Repository, test.want)
		}
	}
}
