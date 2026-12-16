package replay

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func referenceScenario() Scenario {
	return Scenario{
		Version: artifactVersion, Fixture: Fixture{BatchRecord: "A", NewRecord: "B"},
		Decisions: []Decision{{Action: commitFirst, Record: "B"}},
	}
}

func TestArtifactRoundTrip(t *testing.T) {
	scenario := referenceScenario()
	original := Artifact{
		Identity: Identity{TestID: "TestCollectorWorker", BuildDigest: "build", ReplayRevision: "revision",
			Toolchain: "go1.26.12", Target: "linux/amd64", Features: []string{"rt"},
			FixtureDigest: scenario.Fixture.digest(), Seed: 1},
		Scenario: scenario,
		Expected: Evidence{
			Records:  []Record{{Sequence: 1, Boundary: &Boundary{ID: 1, Choices: []string{ackFirst, commitFirst}}}},
			Verdicts: []Verdict{{Name: preservationCheck, Exercised: true}},
			Checksum: "checksum",
		},
	}
	data, err := original.encode()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeArtifact(data)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := decoded.encode()
	if err != nil || !bytes.Equal(data, roundTrip) {
		t.Fatalf("canonical round trip changed: %s, %v", roundTrip, err)
	}
}

func TestScenarioValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Scenario)
		want string
	}{
		{"unknown action", func(s *Scenario) { s.Decisions[0].Action = "erase" }, "decisions[0].action"},
		{"version", func(s *Scenario) { s.Version++ }, "version"},
		{"step limit", func(s *Scenario) {
			s.Decisions = append(slices.Repeat([]Decision{{Action: observe, Record: "A"}}, maxDecisions), s.Decisions...)
		}, "128 steps"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scenario := referenceScenario()
			tc.edit(&scenario)
			if _, err := encodeScenario(scenario); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
	if _, err := decodeScenario(make([]byte, maxInputBytes+1)); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Fatalf("oversized input: %v", err)
	}
	if _, err := decodeScenario([]byte(`{"unexpected":true}`)); err == nil || !strings.Contains(err.Error(), "unexpected") {
		t.Fatalf("unexpected input field: %v", err)
	}
}
