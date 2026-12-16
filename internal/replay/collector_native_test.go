//go:build !sim

package replay

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestCollectorContinuations(t *testing.T) {
	driver := new(adapter)
	run := func(s Scenario) Artifact {
		t.Helper()
		artifact, err := driver.run(t, s, 1)
		if err != nil {
			t.Fatal(err)
		}
		return artifact
	}

	scenario := referenceScenario()
	lost := run(scenario)
	scenario.Decisions[0].Action = ackFirst
	saved := run(scenario)
	for _, a := range []Artifact{lost, saved} {
		initial := a.Expected.Records[0].Observation
		if initial == nil || !slices.Equal(initial.Records, []string{"A"}) {
			t.Fatalf("unexpected initial observation: %+v", initial)
		}
	}
	checkFinal(t, lost, nil, false)
	checkFinal(t, saved, []string{"B"}, true)

	scenario.Fixture.NewRecord = "C"
	scenario.Decisions[0].Record = "C"
	checkFinal(t, run(scenario), []string{"C"}, true)
}

func checkFinal(t *testing.T, result Artifact, want []string, preserved bool) {
	t.Helper()
	records := result.Expected.Records
	final := records[len(records)-1].Observation
	if final == nil || final.Kind != "final" || !slices.Equal(final.Records, want) {
		t.Fatalf("unexpected final observation: %+v", final)
	}
	if !slices.Equal(result.Expected.Verdicts, []Verdict{{Name: preservationCheck, Exercised: true, Passed: preserved}}) {
		t.Fatalf("unexpected verdicts: %+v", result.Expected.Verdicts)
	}
}

func TestDecodeFramesRejectsBrokenStreams(t *testing.T) {
	logEntry := func(payload string) string {
		data, err := json.Marshal(map[string]string{"msg": eventTag, "frame": payload})
		if err != nil {
			t.Fatal(err)
		}
		return string(data) + "\n"
	}
	finish := logEntry(`{"sequence":1,"terminal":{"verdicts":[{"name":"property","exercised":true,"passed":true}]}}`)
	for _, tc := range []struct{ name, logs, want string }{
		{"missing", "", "missing terminal"},
		{"repeated", finish + finish, "after terminal"},
		{"malformed", logEntry("{"), "malformed replay frame"},
		{"reordered", logEntry(`{"sequence":2}`) + finish, "expected 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := decodeFrames([]byte(tc.logs)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestStalledFixtureDiscardsWorker(t *testing.T) {
	driver := new(adapter)
	scenario := referenceScenario()
	_, err := driver.run(t, scenario, 1)
	if err != nil {
		t.Fatal(err)
	}
	oldWorker := driver.worker
	scenario.Fixture.Stall = true
	stalled, err := driver.run(t, scenario, 1)
	if err == nil || !strings.Contains(err.Error(), "incomplete worker run") ||
		stalled.Expected.Checksum != "" || driver.worker != nil {
		t.Fatalf("stalled run returned %+v with error %v, worker %p", stalled, err, driver.worker)
	}
	scenario.Fixture.Stall = false
	fresh, err := driver.run(t, scenario, 1)
	if err != nil || driver.worker == oldWorker {
		t.Fatalf("replacement worker: %p, error %v", driver.worker, err)
	}
	checkFinal(t, fresh, nil, false)
}

func TestWorkerLogLimit(t *testing.T) {
	if _, _, err := decodeFrames(make([]byte, maxLogBytes+1)); err == nil || !strings.Contains(err.Error(), "worker log exceeds") {
		t.Fatalf("oversized log: %v", err)
	}
}
