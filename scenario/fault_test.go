package scenario

import (
	"context"
	"reflect"
	"sync"
	"testing"

	"github.com/jalsol/everett/internal/testprotocol"
)

type recordingApplier struct {
	mu       sync.Mutex
	applied  []string
	reverted []string
}

func (a *recordingApplier) apply(class testprotocol.FaultClass, target string) (func() error, string, error) {
	a.mu.Lock()
	a.applied = append(a.applied, class.Class+"@"+target)
	a.mu.Unlock()
	return func() error {
		a.mu.Lock()
		a.reverted = append(a.reverted, class.Class+"@"+target)
		a.mu.Unlock()
		return nil
	}, "ok", nil
}

func testFaultController(t *testing.T, profile testprotocol.FaultProfile, seed int64, applier faultApplier) *faultController {
	t.Helper()
	run, err := newWorkloadRun(Workload{Run: func(context.Context, *WorkloadContext) error { return nil }}, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	run.start = run.start.AddDate(0, 0, 0)
	return &faultController{run: run, profile: profile, seed: seed, digest: profile.Digest(), applier: applier, active: make(map[int]activeFault)}
}

func TestFaultControllerDeterminism(t *testing.T) {
	profile := testprotocol.FaultProfile{
		Version: testprotocol.FaultProfileVersion,
		Classes: []testprotocol.FaultClass{{
			Class: testprotocol.FaultNetworkPartition, Targets: []string{"10.0.0.1->10.0.0.2"},
			Rate: 0.5, MinDurationNS: int64(10 * faultTickInterval), MaxDurationNS: int64(20 * faultTickInterval),
		}},
	}
	run := func(seed int64) []testprotocol.FaultInjection {
		controller := testFaultController(t, profile, seed, &recordingApplier{})
		for slot := 1; slot <= 30; slot++ {
			controller.tick(slot)
		}
		return controller.faults()
	}
	first, second := run(1), run(1)
	if len(first) == 0 {
		t.Fatal("seeded profile injected no fault")
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("same seed changed fault history:\n%+v\n%+v", first, second)
	}
	if other := run(2); reflect.DeepEqual(first, other) {
		t.Fatalf("different seeds produced the same fault history: %+v", first)
	}
}

func TestFaultControllerAppliesAndReverts(t *testing.T) {
	applier := &recordingApplier{}
	profile := testprotocol.FaultProfile{
		Version: testprotocol.FaultProfileVersion,
		Classes: []testprotocol.FaultClass{{
			Class: testprotocol.FaultNetworkPartition, Targets: []string{"10.0.0.1->10.0.0.2"},
			Rate: 1, MinDurationNS: int64(faultTickInterval), MaxDurationNS: int64(faultTickInterval),
		}},
	}
	controller := testFaultController(t, profile, 3, applier)
	controller.tick(1)
	if len(applier.applied) != 1 {
		t.Fatalf("applied faults = %v", applier.applied)
	}
	controller.tick(2)
	if len(applier.reverted) != 1 {
		t.Fatalf("reverted faults = %v", applier.reverted)
	}
	faults := controller.faults()
	if len(faults) < 1 || faults[0].EndNS-faults[0].StartNS != int64(faultTickInterval) {
		t.Fatalf("fault interval: %+v", faults)
	}
	// A paused controller schedules no new fault while existing faults stay recorded.
	controller.run.paused = true
	before := len(controller.faults())
	controller.tick(3)
	if after := len(controller.faults()); after != before {
		t.Fatalf("paused controller scheduled a fault: before %d after %d", before, after)
	}
	controller.run.paused = false
}
