package scenario

import (
	"context"
	"fmt"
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
	return &faultController{run: run, profile: profile, seed: seed, digest: profile.Digest(), applier: applier, active: make(map[int]activeFault), done: make(map[string]bool)}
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

func TestFaultPauseRecordsActiveFault(t *testing.T) {
	applier := &recordingApplier{}
	profile := testprotocol.FaultProfile{
		Version: testprotocol.FaultProfileVersion,
		Classes: []testprotocol.FaultClass{{
			Class: testprotocol.FaultNetworkPartition, Targets: []string{"10.0.0.1->10.0.0.2"},
			Rate: 1, MinDurationNS: int64(100 * faultTickInterval), MaxDurationNS: int64(100 * faultTickInterval),
		}},
	}
	controller := testFaultController(t, profile, 1, applier)
	controller.tick(1)
	controller.run.faults = controller
	ctx := &WorkloadContext{run: controller.run}
	ctx.PauseFaults()
	if len(controller.run.pauseActive) != 1 || controller.run.pauseActive[0] != "network-partition@10.0.0.1->10.0.0.2" {
		t.Fatalf("pause start did not record the active fault: %v", controller.run.pauseActive)
	}
	before := len(controller.faults())
	controller.tick(20) // The active partition expires while paused; no new fault may start.
	if after := len(controller.faults()); after != before {
		t.Fatalf("new fault started during pause: %d -> %d", before, after)
	}
	ctx.ResumeFaults()
	if len(controller.run.pauses) != 1 || len(controller.run.pauses[0].Active) != 1 {
		t.Fatalf("pause evidence: %+v", controller.run.pauses)
	}
}

func TestFaultHooks(t *testing.T) {
	profile := testprotocol.FaultProfile{
		Version: testprotocol.FaultProfileVersion,
		Classes: []testprotocol.FaultClass{{Class: testprotocol.FaultHook, Rate: 1, Targets: []string{"custom"}}},
	}
	controller := testFaultController(t, profile, 1, &recordingApplier{})
	calls := 0
	ctx := &WorkloadContext{run: controller.run}
	ctx.AddFaultHook("sample", func() error {
		calls++
		return nil
	})
	controller.tick(1)
	if calls != 1 {
		t.Fatalf("hook calls = %d", calls)
	}
	faults := controller.faults()
	if len(faults) != 1 || faults[0].Class != testprotocol.FaultHook || faults[0].Target != "sample" || faults[0].Detail != "ok" {
		t.Fatalf("hook evidence: %+v", faults)
	}
	for name, hook := range map[string]func() error{
		"error": func() error { return fmt.Errorf("dependency failed") },
		"panic": func() error { panic("hook panic") },
	} {
		t.Run(name, func(t *testing.T) {
			controller := testFaultController(t, profile, 1, &recordingApplier{})
			ctx := &WorkloadContext{run: controller.run}
			ctx.AddFaultHook("failing", hook)
			controller.tick(1)
			if err := controller.run.invalidErr(); err == nil {
				t.Fatal("hook failure was not incomplete")
			}
			faults := controller.faults()
			if len(faults) != 1 || faults[0].Detail == "ok" {
				t.Fatalf("hook failure evidence: %+v", faults)
			}
		})
	}
}

func TestPairedOutage(t *testing.T) {
	for _, class := range []string{testprotocol.FaultNodeCrashRestart, testprotocol.FaultFilesystemCrashRestart} {
		t.Run(class, func(t *testing.T) {
			profile := testprotocol.FaultProfile{Version: 1, Classes: []testprotocol.FaultClass{{Class: class, Targets: []string{"store"}}}}
			if err := profile.ValidateFeatures([]string{"rt", "fs"}); err != nil {
				t.Fatal(err)
			}
			a := &recordingApplier{}
			c := testFaultController(t, profile, 1, a)
			c.tick(1)
			w := &WorkloadContext{run: c.run}
			w.PauseFaults()
			c.tick(2)
			if len(a.reverted) != 0 {
				t.Fatal("early restart")
			}
			c.tick(3)
			w.ResumeFaults()
			c.tick(4)
			c.stop()
			if len(a.applied) != 1 || len(a.reverted) != 1 || c.run.invalidErr() != nil {
				t.Fatalf("pair: %+v %v", a, c.run.invalidErr())
			}
			c = testFaultController(t, profile, 1, a)
			c.tick(1)
			c.stop()
			if c.run.invalidErr() == nil || len(a.reverted) != 1 {
				t.Fatal("premature teardown counted as restart")
			}
		})
	}
}
