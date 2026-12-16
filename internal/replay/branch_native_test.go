//go:build !sim

package replay

import (
	"errors"
	"slices"
	"testing"
)

func history(depth int, completion string) Scenario {
	scenario := referenceScenario()
	scenario.Decisions[0].Action = completion
	prefix := slices.Repeat([]Decision{{Action: observe, Record: scenario.Fixture.BatchRecord}}, depth-1)
	scenario.Decisions = append(prefix, scenario.Decisions...)
	return scenario
}

func TestReplaySiblingAndRejectDrift(t *testing.T) {
	const fork = 4
	first := new(adapter)
	siblingWorker := new(adapter)
	run := func(driver *adapter, scenario Scenario) Artifact {
		t.Helper()
		result, err := driver.run(t, scenario, 1)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	lost := run(first, history(fork, commitFirst))
	sibling := run(siblingWorker, history(fork+1, ackFirst))
	checkFinal(t, lost, nil, false)
	checkFinal(t, sibling, []string{"B"}, true)
	if lost.Expected.Checksum == "" || sibling.Expected.Checksum == "" ||
		lost.Expected.Checksum == sibling.Expected.Checksum {
		t.Fatal("expected distinct nonempty checksums after the fork")
	}
	fingerprint, err := verifyPrefix(lost, sibling, fork)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sibling: fork=%d fingerprint=%s", fork, fingerprint)

	changed := lost
	changed.Expected.Records = slices.Clone(lost.Expected.Records)
	prefix, found := throughBoundary(changed.Expected.Records, 2)
	if !found {
		t.Fatal("missing earlier boundary")
	}
	index := len(prefix) - 1
	earlier := *changed.Expected.Records[index].Boundary
	earlier.Choices = slices.Delete(slices.Clone(earlier.Choices), 0, 1)
	changed.Expected.Records[index].Boundary = &earlier
	replayed := run(first, history(fork, commitFirst))
	checkFinal(t, changed, nil, false)
	checkFinal(t, replayed, nil, false)
	if err := verifyExact(lost, replayed); err != nil {
		t.Fatalf("unmodified history failed verification: %v", err)
	}
	_, err = verifyPrefix(changed, replayed, fork)
	var diff *Difference
	if !errors.As(err, &diff) || diff.Boundary != 2 || diff.Record != index+1 {
		t.Fatalf("wrong first difference: %v", err)
	}
	t.Logf("deliberate drift: %v", diff)
}
