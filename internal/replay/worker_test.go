//go:build sim

package replay

import (
	"encoding/json"
	"log/slog"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/neria-cloud/gosim/rt"
)

func TestWorker(t *testing.T) {
	if rt.Info().Toolchain != "go1.26.12" {
		t.Fatalf("unexpected simulation identity: %+v", rt.Info())
	}
}

func TestCollectorWorker(t *testing.T) {
	scenario, err := decodeScenario([]byte(os.Getenv(scenarioEnv)))
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.SetTimeout(virtualLimit); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	outputBytes := 0
	sequence := 0
	emit := func(value frame) {
		sequence++
		value.Sequence = sequence
		if value.Record != nil {
			value.Record.Sequence = sequence
			value.Record.VirtualNS = time.Since(start).Nanoseconds()
		}
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		outputBytes += len(data)
		if outputBytes > maxFrameBytes {
			t.Fatal("replay frame output limit exceeded")
		}
		slog.Info(eventTag, "frame", string(data))
	}
	record := func(kind string, records []string) {
		emit(frame{Record: &Record{Observation: &Observation{Kind: kind, Records: records}}})
	}

	var result terminal
	if scenario.Overlap != nil {
		result = runOverlap(t, scenario, emit)
	} else {
		result.Verdicts = runOriginalCollector(t, scenario, emit, record)
	}
	info := rt.Info()
	result.Identity = Identity{
		TestID: workerTestID, BuildDigest: info.BuildDigest, ReplayRevision: info.ReplayRevision,
		Toolchain: info.Toolchain, Target: info.SimulationOS + "/" + info.SimulationArch,
		Features: info.Features, FixtureDigest: scenario.fixtureDigest(), Seed: info.Seed,
	}
	if scenario.Overlap != nil {
		result.Identity.Trace = overlapTrace
	}
	emit(frame{Terminal: &result})
}

func runOriginalCollector(t *testing.T, scenario Scenario, emit func(frame), record func(string, []string)) []Verdict {
	t.Helper()
	c := collector{pending: []string{scenario.Fixture.BatchRecord}}
	batch := slices.Clone(c.pending)
	record("batch-prepared", c.pending)
	for i, decision := range scenario.Decisions {
		choices := []string{ackFirst, commitFirst}
		if i+1 < maxDecisions {
			choices = append(choices, observe)
		}
		emit(frame{Record: &Record{Boundary: &Boundary{ID: i + 1, Choices: choices}}})
		emit(frame{Record: &Record{Chosen: &decision}})
		if decision.Action == observe {
			time.Sleep(time.Millisecond)
			record("pending", c.pending)
			continue
		}
		if scenario.Fixture.Stall {
			time.Sleep(2 * virtualLimit)
			t.Fatal("stalled fixture exceeded its virtual time limit")
		}
		c.complete(batch, decision, record)
	}
	record("final", c.pending)
	return []Verdict{{Name: preservationCheck, Exercised: true, Passed: slices.Contains(c.pending, scenario.Fixture.NewRecord)}}
}
