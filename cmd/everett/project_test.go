package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/jalsol/everett/internal/replay"
)

func TestExploreAnotherGoModule(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	t.Chdir(project)
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")

	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/account\n\ngo 1.26.12\n\nrequire github.com/jalsol/everett v0.0.0\nreplace github.com/jalsol/everett => "+strconv.Quote(root)+"\n")
	write("account_test.go", `package account
import ("context"; "errors"; "testing"; "github.com/jalsol/everett/scenario")

func TestAccount(t *testing.T) {
    balance := 0
    scenario.RunTest(t, scenario.TestPlan{
        Actions: []scenario.TestAction{
            {Name: "deposit", Run: func(context.Context) error { balance += 20; return nil }},
            {Name: "withdraw", Run: func(context.Context) error {
                if balance >= 10 { balance -= 10 }
                return nil
            }},
        },
        Check: func(context.Context) error {
            if balance != 10 { return errors.New("withdrawal was dropped") }
            return nil
        },
    })
}
`)

	report, _ := dispatch([]string{"explore", "--test", "TestAccount", "--output", filepath.Join(project, "findings")})
	if report.ExitCode != 1 || report.Campaign == nil || !report.Campaign.Exhaustive ||
		report.Campaign.Project == nil || report.Campaign.Project.Package != "example.com/account" {
		t.Fatalf("explore: %+v", report)
	}
	if len(report.Findings) != 1 || !report.Findings[0].Confirmed {
		t.Fatalf("expected one confirmed finding: %+v", report.Findings)
	}
	path := report.Findings[0].Artifact
	inspected, _ := dispatch([]string{"inspect", path})
	if inspected.Artifact == nil {
		t.Fatalf("inspect: %+v", inspected)
	}
	want := []replay.Decision{{Action: "withdraw"}, {Action: "deposit"}}
	if got := inspected.Artifact.Scenario.Decisions; !reflect.DeepEqual(got, want) {
		t.Fatalf("failing order = %v, want %v", got, want)
	}
	replayed, _ := dispatch([]string{"replay", "--mode", "exact", path})
	if replayed.ExitCode != 1 || replayed.Artifact == nil ||
		!reflect.DeepEqual(replayed.Artifact.Expected, inspected.Artifact.Expected) {
		t.Fatalf("exact replay: %+v", replayed)
	}
}
