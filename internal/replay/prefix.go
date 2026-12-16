package replay

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
)

type Difference struct {
	Boundary int
	Record   int
	Detail   string
}

func (d *Difference) Error() string {
	return fmt.Sprintf("boundary %d, record %d: %s", d.Boundary, d.Record, d.Detail)
}

func throughBoundary(records []Record, id int) ([]Record, bool) {
	for i, record := range records {
		if record.Boundary != nil && record.Boundary.ID == id {
			return records[:i+1], true
		}
	}
	return records, false
}

func canonicalRecord(record Record) []byte {
	if record.Boundary != nil {
		boundary := *record.Boundary
		boundary.Choices = slices.Clone(boundary.Choices)
		slices.Sort(boundary.Choices)
		record.Boundary = &boundary
	}
	data, _ := json.Marshal(record) // Records contain only primitive JSON values.
	return data
}

func compareRecords(reference, candidate []Record) (string, error) {
	hash := sha256.New()
	boundary := 0
	for i := 0; i < max(len(reference), len(candidate)); i++ {
		if i < len(reference) && reference[i].Boundary != nil {
			boundary = reference[i].Boundary.ID
		}
		switch {
		case i >= len(reference):
			return "", &Difference{boundary, i + 1, "unexpected candidate record"}
		case i >= len(candidate):
			return "", &Difference{boundary, i + 1, "missing candidate record"}
		}
		left, right := canonicalRecord(reference[i]), canonicalRecord(candidate[i])
		if !bytes.Equal(left, right) {
			return "", &Difference{boundary, i + 1, fmt.Sprintf("expected %s, observed %s", left, right)}
		}
		hash.Write(left)
		hash.Write([]byte{'\n'})
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func verifyPrefix(reference, candidate Artifact, fork int) (string, error) {
	if !reflect.DeepEqual(reference.Identity, candidate.Identity) {
		return "", fmt.Errorf("incompatible initial replay identity")
	}
	left, leftFound := throughBoundary(reference.Expected.Records, fork)
	right, rightFound := throughBoundary(candidate.Expected.Records, fork)
	fingerprint, err := compareRecords(left, right)
	if err != nil {
		return "", err
	}
	if !leftFound || !rightFound {
		return "", &Difference{fork, len(left) + 1, "missing fork boundary"}
	}
	return fingerprint, nil
}
