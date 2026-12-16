//go:build !sim

package replay

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/neria-cloud/gosim/metatesting"
)

// The adapter first subscribes to Done after handing off the request to its
// worker goroutine. Cancel there so the test needs no timing assumptions.
type cancelOnWait struct {
	context.Context
	cancel context.CancelFunc
}

func (c cancelOnWait) Done() <-chan struct{} {
	c.cancel()
	return c.Context.Done()
}

func TestWorkerCancellationAndCleanup(t *testing.T) {
	driver := new(adapter)
	input := overlapScenario(true, true, collectB)
	const seed = 1
	var original Artifact
	var canceledWorker *metatesting.MetaT

	if !t.Run("cancel and reap", func(t *testing.T) {
		var err error
		original, err = driver.run(t, input, seed)
		if err != nil {
			t.Fatal(err)
		}
		canceledWorker = driver.worker
		// This check runs after Everett's cancellation cleanup and before
		// GoSim's fallback cleanup, in reverse registration order.
		t.Cleanup(func() {
			if _, err := canceledWorker.ListTests(); err == nil || !strings.Contains(err.Error(), "runner is closed") {
				t.Errorf("canceled worker still accepted requests: %v", err)
			}
			if err := canceledWorker.Close(); err != nil {
				t.Errorf("canceled worker did not exit cleanly: %v", err)
			}
		})

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		canceled, err := driver.runContext(cancelOnWait{Context: ctx, cancel: cancel}, t, input, seed)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("worker request error = %v, want context.Canceled", err)
		}
		if !reflect.DeepEqual(canceled, Artifact{}) {
			t.Fatalf("canceled request returned an artifact: %+v", canceled)
		}
		if driver.worker != nil {
			t.Fatal("adapter retained ownership of the canceled worker")
		}
	}) {
		return
	}

	replayed, err := driver.run(t, input, seed)
	if err != nil {
		t.Fatal(err)
	}
	if driver.worker == canceledWorker {
		t.Fatal("adapter reused the canceled worker")
	}
	if err := verifyExact(original, replayed); err != nil {
		t.Fatalf("replacement worker changed the replay: %v", err)
	}
}
