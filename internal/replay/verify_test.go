package replay

import (
	"errors"
	"testing"
)

func TestExactVerification(t *testing.T) {
	reference := Artifact{
		Scenario: referenceScenario(),
		Identity: Identity{BuildDigest: "build"},
		Expected: Evidence{Checksum: "checksum", Records: sampleTrace(),
			Verdicts: []Verdict{{Name: preservationCheck, Exercised: true}}},
	}
	if err := verifyExact(reference, reference); err != nil {
		t.Fatalf("repeat of a property violation should match: %v", err)
	}
	for _, tc := range []struct {
		name string
		edit func(*Artifact)
		want error
	}{
		{"changed build", func(a *Artifact) { a.Identity.BuildDigest = "another" }, errIncompatible},
		{"changed checksum", func(a *Artifact) { a.Expected.Checksum = "another" }, errReproducibility},
		{"missing checksum", func(a *Artifact) { a.Expected.Checksum = "" }, errMissingEvidence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actual := reference
			tc.edit(&actual)
			if err := verifyExact(reference, actual); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
	actual := reference
	actual.Expected.Checksum = ""
	actual.Expected.Verdicts = []Verdict{{Name: preservationCheck, Passed: true}}
	if _, err := verifyRegression(reference, actual); !errors.Is(err, errMissingEvidence) {
		t.Fatalf("accepted unexercised property: %v", err)
	}
	actual.Expected.Verdicts[0].Exercised = true
	if _, err := verifyRegression(reference, actual); err != nil {
		t.Fatalf("regression must accept new evidence without checksum: %v", err)
	}
}
