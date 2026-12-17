package scenario

import (
	"context"
	"errors"
	"fmt"

	"github.com/jalsol/everett/internal/testprotocol"
)

type mutationHit struct {
	point  testprotocol.Mutation
	resume chan struct{}
}
type autoDriver struct {
	trace testprotocol.AutoTrace
	hits  chan mutationHit
}

func newAutoDriver(plan testprotocol.AutoPlan) *autoDriver {
	return &autoDriver{trace: testprotocol.AutoTrace{Plan: plan}, hits: make(chan mutationHit)}
}

// Only the supervisor owns the trace. No lock held by a crashing machine
// may be needed by a survivor.
func (a *autoDriver) observe(node, site, op string) {
	hit := mutationHit{testprotocol.Mutation{Node: node, Site: site, Operation: op}, make(chan struct{})}
	a.hits <- hit
	<-hit.resume
}

func (a *autoDriver) execute(ctx context.Context, w *WorkloadContext, workload Workload) error {
	checks := map[string]func(context.Context, *WorkloadContext, CrashState) error{}
	for _, node := range workload.Nodes {
		if node.Recover != nil {
			checks[node.Name] = node.Recover
		}
	}
	if len(checks) == 0 {
		return errors.New("automatic exploration requires Node.Recover")
	}
	driver, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- workload.Run(driver, w) }()
	plan := a.trace.Plan
	for {
		select {
		case err := <-done:
			if err != nil {
				return err
			}
			if plan.Target != 0 {
				return fmt.Errorf("automatic crash point %d was not reached", plan.Target)
			}
			if len(a.trace.Points) == 0 {
				return errors.New("no supported mutations observed on recovery nodes")
			}
			return nil
		case hit := <-a.hits:
			if len(a.trace.Points) < plan.MaxPoints {
				a.trace.Points = append(a.trace.Points, hit.point)
			} else {
				a.trace.Truncated = true
			}
			if plan.Target == 0 || len(a.trace.Points) != plan.Target {
				close(hit.resume)
				continue
			}
			if err := w.run.recovery.nodes.crashAtMutation(hit.point.Node); err != nil {
				return err
			}
			cancel()
			if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
				return err
			}
			_, err := w.checkCrashStates(hit.point.Node, CrashOptions{MaxStates: plan.MaxStates}, func(ctx context.Context, state CrashState) error {
				return checks[hit.point.Node](ctx, w, state)
			})
			return err
		}
	}
}
