//go:build !sim

package replay

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/neria-cloud/gosim/metatesting"
)

func TestCollectorContinuations(t *testing.T) {
	worker := metatesting.ForPackage(t, metatesting.Options{})
	run := func(s Scenario) Artifact {
		t.Helper()
		artifact, err := runScenario(t, worker, s, 1)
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
