//go:build !sim

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jalsol/everett/scenario"
)

func TestDurabilityReplay(t *testing.T) {
	if testing.Short() {
		t.Skip("uses GoSim workers")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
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
	for _, name := range []string{"go.mod", "go.sum", "gosim.json", "faults.json", "store_test.go"} {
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
	summary, _ := dispatch([]string{"fuzz", "--test", "TestDurability", "--fault-profile", "faults.json", "--runs", "12", "--wall", "2m"})
	if summary.ExitCode != 1 || len(summary.Findings) != 1 || !summary.Findings[0].Confirmed {
		t.Fatalf("campaign: %+v %+v", summary, summary.Program)
	}
	artifact := summary.Findings[0].Artifact
	exact, _ := dispatch([]string{"replay", "--mode", "exact", artifact})
	if exact.ExitCode != 1 || exact.Artifact == nil || exact.Artifact.Program == nil {
		t.Fatalf("exact: %+v", exact)
	}
	p := exact.Artifact.Program
	if len(p.Events) != 4 || p.Events[0].Name != "node-start" ||
		p.Events[1].Name != "acknowledged" || p.Events[2].Name != "node-crash" ||
		p.Events[3].Name != "node-restart" || p.Events[3].Fields["generation"] != "2" ||
		len(p.Faults) != 1 || p.Events[3].AtNS-p.Events[2].AtNS != p.Faults[0].EndNS-p.Faults[0].StartNS {
		t.Fatalf("events=%+v faults=%+v", p.Events, p.Faults)
	}
	write("store_test.go", strings.Replace(source, "syncBeforeAck = false", "syncBeforeAck = true", 1))
	regression, _ := dispatch([]string{"replay", "--mode", "regression", artifact})
	if regression.ExitCode != 0 || len(regression.Verdicts) != 1 || regression.Verdicts[0].Name != "acknowledged-write-survives" ||
		regression.Verdicts[0].Property == nil || regression.Verdicts[0].Property.Status != scenario.Satisfied {
		t.Fatalf("regression: %+v", regression)
	}
}
