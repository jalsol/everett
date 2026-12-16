package replay

import (
	"errors"
	"slices"
	"testing"
)

func sampleTrace() []Record {
	return []Record{
		{Sequence: 1, Observation: &Observation{Kind: "batch-prepared", Records: []string{"A"}}},
		{Sequence: 2, Boundary: &Boundary{ID: 1, Choices: []string{ackFirst, commitFirst, observe}}},
		{Sequence: 3, Chosen: &Decision{Action: observe, Record: "A"}},
		{Sequence: 4, VirtualNS: 1, Observation: &Observation{Kind: "pending", Records: []string{"A"}}},
		{Sequence: 5, VirtualNS: 1, Boundary: &Boundary{ID: 2, Choices: []string{ackFirst, commitFirst, observe}}},
		{Sequence: 6, VirtualNS: 1, Chosen: &Decision{Action: commitFirst, Record: "B"}},
		{Sequence: 7, VirtualNS: 1, Observation: &Observation{Kind: "final"}},
	}
}

func TestVerifyPrefix(t *testing.T) {
	left := Artifact{Expected: Evidence{Records: sampleTrace()}}
	original, err := verifyPrefix(left, left, 2)
	if err != nil || original == "" {
		t.Fatalf("reference fingerprint = %q, %v", original, err)
	}
	right := Artifact{Expected: Evidence{Records: sampleTrace()}}
	right.Expected.Records[1].Boundary.Choices = []string{observe, commitFirst, ackFirst}
	right.Expected.Records[5].Chosen.Action = ackFirst
	right.Expected.Records[6].Observation.Records = []string{"B"}
	right.Expected.Records = append(right.Expected.Records, Record{Sequence: 8, Observation: &Observation{Kind: "extra"}})
	got, err := verifyPrefix(left, right, 2)
	if err != nil || got != original {
		t.Fatalf("sibling fingerprint = %q, %v", got, err)
	}
	if left.Expected.Records[1].Boundary.Choices[0] != ackFirst ||
		right.Expected.Records[1].Boundary.Choices[0] != observe {
		t.Fatal("comparison changed a stored choice set")
	}
}

func TestVerifyPrefixFirstDifference(t *testing.T) {
	for _, tc := range []struct {
		name             string
		change           func([]Record) []Record
		boundary, record int
	}{
		{"reordered events", func(records []Record) []Record {
			records[2], records[3] = records[3], records[2]
			return records
		}, 1, 3},
		{"missing observation", func(records []Record) []Record {
			return slices.Delete(records, 3, 4)
		}, 1, 4},
		{"virtual time", func(records []Record) []Record {
			records[3].VirtualNS++
			return records
		}, 1, 4},
		{"chosen input", func(records []Record) []Record {
			records[2].Chosen.Record = "B"
			return records
		}, 1, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left := Artifact{Expected: Evidence{Records: sampleTrace()}}
			right := Artifact{Expected: Evidence{Records: tc.change(sampleTrace())}}
			_, err := verifyPrefix(left, right, 2)
			var diff *Difference
			if !errors.As(err, &diff) || diff.Boundary != tc.boundary || diff.Record != tc.record {
				t.Fatalf("first difference: %v", err)
			}
		})
	}
}
