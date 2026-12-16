//go:build !sim

package replay

import (
	"slices"
	"testing"
	"time"
)

func TestReconstructionCost(t *testing.T) {
	const trials = 10
	driver := new(adapter)
	if _, err := driver.run(t, history(1, commitFirst), 1); err != nil {
		t.Fatal(err)
	}
	for _, depth := range []int{1, 10, 100} {
		scenario := history(depth, commitFirst)
		samples := make([]time.Duration, 0, trials)
		for range trials {
			started := time.Now()
			run, err := driver.run(t, scenario, 1)
			samples = append(samples, time.Since(started))
			if err != nil {
				t.Fatal(err)
			}
			prefix, found := throughBoundary(run.Expected.Records, depth)
			if !found || len(prefix) != 2+3*(depth-1) {
				t.Fatalf("incomplete reconstructed prefix at depth %d", depth)
			}
			if got := prefix[len(prefix)-1].VirtualNS; got != int64(time.Duration(depth-1)*time.Millisecond) {
				t.Fatalf("depth %d ended at virtual time %dns", depth, got)
			}
			checkFinal(t, run, nil, false)
		}
		slices.Sort(samples)
		median := (samples[trials/2-1] + samples[trials/2]) / 2
		t.Logf("reconstruction: depth=%d runs=%d min=%s median=%s max=%s",
			depth, trials, samples[0], median, samples[trials-1])
	}
}
