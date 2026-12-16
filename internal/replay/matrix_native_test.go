//go:build !sim

package replay

import (
	"reflect"
	"slices"
	"testing"
)

func TestReplayMatrix(t *testing.T) {
	const groups, perGroup = 5, 20
	scenario := referenceScenario()
	alternate := referenceScenario()
	alternate.Decisions[0].Action = ackFirst
	run := func(driver *adapter, s Scenario, seed int64) Artifact {
		t.Helper()
		a, err := driver.run(t, s, seed)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}

	baseline := new(adapter)
	reference := run(baseline, scenario, 1)
	checkFinal(t, reference, nil, false)
	baseline.discard()

	var identity, trace, verdicts, checksum, exact int
	fresh, reused := 0, 0
	for group := 0; group < groups; group++ {
		driver := new(adapter)
		for i := 0; i < perGroup; i++ {
			if i > 0 {
				run(driver, alternate, int64(2+group*perGroup+i))
				reused++
			} else {
				fresh++
			}
			actual := run(driver, scenario, 1)
			if reflect.DeepEqual(reference.Identity, actual.Identity) {
				identity++
			}
			if _, err := compareRecords(reference.Expected.Records, actual.Expected.Records); err == nil {
				trace++
			}
			if slices.Equal(reference.Expected.Verdicts, actual.Expected.Verdicts) {
				verdicts++
			}
			if reference.Expected.Checksum != "" && actual.Expected.Checksum == reference.Expected.Checksum {
				checksum++
			}
			if err := verifyExact(reference, actual); err != nil {
				t.Errorf("group %d replay %d: %v (checksums %s / %s)", group+1, i+1, err,
					reference.Expected.Checksum, actual.Expected.Checksum)
			} else {
				exact++
			}
		}
		driver.discard()
	}
	t.Logf("matrix: fresh=%d reused=%d intervening_seeds=%d identity=%d trace=%d verdicts=%d checksum=%d exact=%d",
		fresh, reused, reused, identity, trace, verdicts, checksum, exact)
	t.Logf("matrix reference: build=%s replay=%s seed=%d checksum=%s",
		reference.Identity.BuildDigest, reference.Identity.ReplayRevision,
		reference.Identity.Seed, reference.Expected.Checksum)
	if exact != groups*perGroup {
		t.Fatalf("matched %d/%d exact reruns", exact, groups*perGroup)
	}
}
