package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jalsol/everett/internal/replay"
)

func TestRenderExplorationShowsFailingOrderAndTrace(t *testing.T) {
	path := filepath.Join("..", "..", "docs", "synthetic-regressions", "overlap-lost-record.json")
	summary := replay.NewSummary("explore", 1, "")
	summary.Findings = []replay.FindingReport{{
		Signature: replay.ViolationSignature{Property: "preserve-unacknowledged-record", Affected: []string{"B"}},
		Confirmed: true,
		Artifact:  path,
	}}

	short := renderExploration(summary, ".gosim/everett", false)
	for _, line := range []string{
		"Order: collect B -> finish-sync",
		"Follow-up expected [B], received []",
		"Replay: '.gosim/everett' replay --mode exact '" + path + "'",
	} {
		if !strings.Contains(short, line) {
			t.Fatalf("short summary missing %q:\n%s", line, short)
		}
	}
	if strings.Contains(short, "Recorded events") {
		t.Fatalf("short summary includes the detailed timeline:\n%s", short)
	}

	trace := renderExploration(summary, ".gosim/everett", true)
	for _, record := range replay.Inspect(path).Artifact.Expected.Records {
		if !strings.Contains(trace, fmt.Sprintf("\n    %d. ", record.Sequence)) {
			t.Fatalf("trace is missing record %d", record.Sequence)
		}
	}
	for _, line := range []string{
		"Started collect #1",
		"Collector accepted A",
		"Peer received [A]",
		"Peer held its reply",
		"Options at decision 1: collect or finish-sync",
		"Choose collect B",
		"Collector accepted B",
		"Coordinator saw collect #3 finish",
		"Choose finish-sync",
		"Peer reply released",
		"Peer acknowledged [A]",
		"First sync finished",
		"Follow-up sync started",
		"Follow-up sync finished",
		"Coordinator saw follow-up-sync #4 finish",
		"Follow-up expected [B], received []",
	} {
		var found bool
		_, trace, found = strings.Cut(trace, line)
		if !found {
			t.Fatalf("event missing or out of order: %q", line)
		}
	}
}

func TestRenderExplorationPreservesIncompleteOutcome(t *testing.T) {
	summary := replay.NewSummary("explore", 2, "wall-time limit")
	summary.Findings = []replay.FindingReport{{
		Signature:  replay.ViolationSignature{Property: "preserve-unacknowledged-record"},
		Evidence:   "finding-evidence.json",
		Diagnostic: "replay timed out",
	}}
	out := renderExploration(summary, "everett", true)
	if !strings.Contains(out, "Exploration incomplete: wall-time limit") ||
		!strings.Contains(out, "Unconfirmed finding") ||
		!strings.Contains(out, "replay timed out") ||
		strings.Contains(out, "Replay:") {
		t.Fatalf("unexpected output for incomplete exploration:\n%s", out)
	}
}
