package scenario

import (
	"context"
	"errors"
	"slices"

	"github.com/jalsol/everett/internal/testprotocol"
)

// CrashOptions bounds the number of images checked at one checkpoint.
type CrashOptions struct{ MaxStates uint64 }

// CrashState identifies an image within one run. Both numbers start at one.
type CrashState struct {
	Node              string
	Checkpoint, Index uint64
}

// CrashReport describes the checked prefix. Exhausted means no images remained.
type CrashReport = testprotocol.CrashCheck

type recoveryRun struct {
	ctx      context.Context
	nodes    *workloadNodes
	fs, busy bool
	checks   []CrashReport
	machine  uint64
	state    CrashState
}

// CheckCrashStates crashes node at this point and leaves it down. Each check
// runs on a fresh machine with one restored filesystem. Use workload assertions
// for property violations. Returning an error makes the run incomplete.
func (w *WorkloadContext) CheckCrashStates(node string, opts CrashOptions, check func(context.Context, CrashState) error) (report CrashReport, err error) {
	r := w.run
	if r.auto != nil {
		err = errors.New("explicit and automatic checkpoints cannot be combined")
		r.setInvalid("%v", err)
		return report, err
	}
	return w.checkCrashStates(node, opts, check)
}

func (w *WorkloadContext) checkCrashStates(node string, opts CrashOptions, check func(context.Context, CrashState) error) (report CrashReport, err error) {
	r := w.run
	report = CrashReport{Node: node, MaxStates: opts.MaxStates}
	defer func() {
		if err != nil {
			r.setInvalid("checkpoint on %q: %v", node, err)
		}
	}()
	r.mu.Lock()
	if r.recovery.busy {
		r.mu.Unlock()
		return report, errors.New("overlapping crash checkpoints")
	}
	r.recovery.busy = true
	number := uint64(len(r.recovery.checks)) + 1
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.recovery.busy = false
		if err == nil {
			r.recovery.checks = append(r.recovery.checks, report)
		} else {
			// An unfinished checkpoint has no report. Keep its assertions out of
			// the response so validation cannot mask the original callback error.
			r.evaluations = slices.DeleteFunc(r.evaluations, func(e AssertionEvaluation) bool { return e.Checkpoint == number })
		}
	}()
	switch {
	case !r.recovery.fs:
		return report, errors.New("CheckCrashStates requires GoSim with fs enabled")
	case r.faults != nil:
		return report, errors.New("scheduled faults cannot be combined with explicit checkpoints")
	case check == nil || opts.MaxStates == 0:
		return report, errors.New("expected positive MaxStates and a recovery callback")
	}
	err = r.enumerateCrashStates(number, &report, check)
	return report, err
}
