//go:build sim

package scenario

import (
	"context"
	"errors"
	"fmt"

	"github.com/neria-cloud/gosim"
	simfs "github.com/neria-cloud/gosim/fs"
)

// Called under the workload lock. Other machines can still emit assertions.
func (r *recoveryRun) currentState() CrashState {
	if r.state.Index != 0 && gosim.CurrentMachine().ID() == r.machine {
		return r.state
	}
	return CrashState{}
}

func (r *workloadRun) enumerateCrashStates(number uint64, report *CrashReport, check func(context.Context, CrashState) error) (err error) {
	node := r.recovery.nodes.nodes[report.Node]
	if node == nil || node.down && r.auto == nil {
		return fmt.Errorf("node %q is not running", report.Node)
	}
	if r.auto == nil {
		if err := node.terminate("checkpoint"); err != nil {
			return err
		}
	} else if !node.down {
		return errors.New("automatic crash did not stop target")
	}
	it, err := simfs.CrashStates(node.machine, simfs.EnumerateOptions{MaxStates: report.MaxStates})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, it.Close()) }()
	for {
		if err := r.recovery.ctx.Err(); err != nil {
			return err
		}
		snapshot, ok, err := it.Next()
		if errors.Is(err, simfs.ErrEnumerationLimit) {
			return nil
		}
		if err != nil {
			return err
		}
		if !ok {
			if report.Checked == 0 {
				return errors.New("no crash states")
			}
			report.Exhausted = true
			return nil
		}
		state := CrashState{Node: report.Node, Checkpoint: number, Index: report.Checked + 1}
		if err := r.checkImage(snapshot, state, check); err != nil {
			return fmt.Errorf("state %d: %w", state.Index, err)
		}
		report.Checked++
	}
}

func (r *workloadRun) checkImage(snapshot simfs.Snapshot, state CrashState, check func(context.Context, CrashState) error) (err error) {
	defer func() { err = errors.Join(err, snapshot.Close()) }()
	var returned bool
	var result error
	m, err := gosim.NewMachine(gosim.MachineConfig{Main: func() {
		ctx, cancel := context.WithCancel(context.WithoutCancel(r.recovery.ctx))
		defer cancel()
		result = check(ctx, state)
		returned = true
	}})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, m.Destroy()) }()
	if err := simfs.Restore(m, snapshot); err != nil {
		return err
	}
	r.mu.Lock()
	r.recovery.machine, r.recovery.state = m.ID(), state
	r.mu.Unlock()
	defer func() { r.mu.Lock(); r.recovery.state = CrashState{}; r.mu.Unlock() }()
	if err := m.Start(); err != nil {
		return err
	}
	exit, err := m.Wait()
	if err != nil {
		return err
	}
	if !returned || exit.Kind != gosim.Graceful {
		return errors.New("recovery callback exited unexpectedly")
	}
	if result != nil {
		return result
	}
	return r.invalidErr()
}
