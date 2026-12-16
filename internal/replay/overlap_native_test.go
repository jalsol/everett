//go:build !sim

package replay

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	overlap "github.com/jalsol/everett/examples/collector"
	"github.com/jalsol/everett/scenario"
)

func TestOverlapOrderings(t *testing.T) {
	driver := new(adapter)
	losses := 0
	for _, first := range []string{finishSync, collect} {
		a, err := driver.run(t, overlapScenario(true, first), 1)
		if err != nil {
			t.Fatal(err)
		}
		peer := overlapEvidence(a)
		if peer == nil || peer.FollowUpUploads == nil {
			t.Fatal("missing follow-up observation")
		}
		preserved := slices.Contains(peer.FollowUpUploads, "B")
		verdict := a.Expected.Verdicts[0]
		if !preserved {
			losses++
			if verdict.Name != overlap.Guarantee || verdict.Property == nil || verdict.Property.Status != scenario.Violation ||
				!strings.Contains(verdict.Property.Detail, "[B]") || verdict.Property.TriggerSequence == 0 {
				t.Fatalf("failure artifact lacks preservation evidence: %+v", verdict.Property)
			}
		}
		if !preserved {
			data, err := a.encode()
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "failure.json")
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			report := Inspect(path)
			peer := report.PeerEvidence
			if report.ExitCode != 0 || peer == nil ||
				!slices.Equal(peer.Accepted, []string{"A", "B"}) ||
				!slices.Equal(peer.FirstAcknowledged, []string{"A"}) ||
				!slices.Equal(peer.ExpectedFollowUp, []string{"B"}) ||
				peer.FollowUpUploads == nil || len(peer.FollowUpUploads) != 0 ||
				!slices.Equal(report.Artifact.Expected.Verdicts[0].Property.Affected, []string{"B"}) {
				t.Fatalf("inspection lost peer observations or the omission: %+v", peer)
			}
		}

		if preserved != (first == finishSync) || !verdict.Exercised || verdict.Passed != preserved {
			t.Fatalf("first=%s preserved=%v verdict=%+v", first, preserved, verdict.Property)
		}
		if directory := os.Getenv("EVERETT_CORPUS_EXPORT"); directory != "" && first == collect {
			repeated, err := driver.run(t, a.Scenario, a.Identity.Seed)
			if err != nil {
				t.Fatal(err)
			}
			if err := verifyExact(a, repeated); err != nil {
				t.Fatal(err)
			}
			data, err := a.encode()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(directory, "overlap-lost-record.json"), append(data, '\n'), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if losses != 1 {
		t.Fatalf("record B lost in %d orderings", losses)
	}
}

func TestControlledOverlapReplays(t *testing.T) {
	first, second := new(adapter), new(adapter)
	run := func(driver *adapter, input Scenario) Artifact {
		t.Helper()
		result, err := driver.run(t, input, 1)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	controlled := run(first, overlapScenario(true, collect))
	data, err := controlled.encode()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := decodeArtifact(data)
	if err != nil {
		t.Fatal(err)
	}
	repeated := run(second, saved.Scenario)
	if err := verifyExact(saved, repeated); err != nil {
		t.Fatal(err)
	}
	if saved.Expected.Verdicts[0].Property.Status != scenario.Violation {
		t.Fatal("preservation failure was not exercised")
	}
	// Retain an explicit link from the release to preparation and the final trace.
	var held uint64
	released := false
	for _, record := range saved.Expected.Records {
		if record.Observation == nil || record.Observation.Event == nil {
			continue
		}
		event := record.Observation.Event
		if event.Occurrence.Name == overlap.Prepared && event.Held {
			held = event.Sequence
		}
		if event.Kind == "release" && held != 0 && slices.Contains(event.Predecessors, held) {
			released = true
		}
	}
	if peer := overlapEvidence(saved); !released || peer == nil || peer.FollowUpUploads == nil {
		t.Fatal("controlled artifact lost checkpoint causality or final evidence")
	}
	passive := run(second, overlapScenario(false, collect))
	for _, record := range passive.Expected.Records {
		if record.Observation != nil && record.Observation.Event != nil && record.Observation.Event.Held {
			t.Fatal("passive rerun emitted a held checkpoint")
		}
	}
	t.Logf("overlap: controlled=%s passive=%s, retained_records=%d checksum=%s",
		saved.Expected.Verdicts[0].Property.Status, passive.Expected.Verdicts[0].Property.Status,
		len(saved.Expected.Records), saved.Expected.Checksum)
}

func TestOverlapReusesWorkerAfterHeldFrontier(t *testing.T) {
	driver := new(adapter)
	input := overlapScenario(true, collect)
	frontier := input
	frontier.Frontier, frontier.Decisions = true, nil
	for range 2 {
		stopped, err := driver.run(t, frontier, 1)
		if err != nil || !stopped.Expected.Frontier || len(stopped.Expected.Verdicts) != 0 {
			t.Fatalf("held frontier = %+v, %v", stopped.Expected, err)
		}
		for _, r := range stopped.Expected.Records {
			if r.Observation != nil && r.Observation.Event != nil && r.Observation.Event.Occurrence.Name == overlap.FollowUp {
				t.Fatal("frontier started the follow-up sync")
			}
		}
		worker := driver.worker
		complete, err := driver.run(t, input, 1)
		if err != nil || driver.worker != worker || complete.Identity.Trace != overlapTrace {
			t.Fatalf("rerun identity = %+v, reused = %v, error = %v", complete.Identity, driver.worker == worker, err)
		}
		if _, err := verifyPrefix(stopped, complete, 1); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHistoricalOverlapInspectionAndExactIncompatibility(t *testing.T) {
	path := filepath.Join("..", "..", "docs", "synthetic-regressions", "archive", "overlap-queue-v1.json")
	inspected := Inspect(path)
	if inspected.ExitCode != 0 || inspected.Artifact == nil || inspected.Artifact.Identity.Trace != "" {
		t.Fatalf("historical inspection = %+v", inspected)
	}
	old := *inspected.Artifact
	current, err := new(adapter).run(t, old.Scenario, old.Identity.Seed)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(verifyExact(old, current), errIncompatible) {
		t.Fatal("old queue-based trace accepted for exact replay")
	}
	// Even with matched build identity, the trace revision is incompatible.
	old.Identity.BuildDigest = current.Identity.BuildDigest
	if !errors.Is(verifyExact(old, current), errIncompatible) {
		t.Fatal("exact replay ignored the trace revision")
	}
}
