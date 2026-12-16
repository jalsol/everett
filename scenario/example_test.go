package scenario_test

import (
	"context"
	"fmt"
	"time"

	"github.com/jalsol/everett/scenario"
)

func ExampleRunner() {
	ctx := context.Background()
	r := scenario.New("collector")
	defer r.Teardown(ctx)
	r.EnableHolds(true)
	require := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	require(r.Register("sync", scenario.Action{Run: func(_ context.Context, op *scenario.Operation, _ string) error {
		return op.Checkpoint("batch-prepared")
	}}))
	require(r.Register("watch", scenario.Action{Run: func(ctx context.Context, _ *scenario.Operation, _ string) error {
		<-ctx.Done()
		return ctx.Err()
	}}))
	syncOp, err := r.Start("sync", "A")
	require(err)
	event, err := r.Await(ctx, syncOp, "batch-prepared", 1)
	require(err)
	fmt.Println(event.Occurrence.Name, event.Held)
	require(r.Release(syncOp, event.Occurrence))
	result, err := r.Join(ctx, syncOp)
	require(err)
	require(result.Err)
	fmt.Println(len(r.Observe().Events))

	watch, err := r.Start("watch", "")
	require(err)
	require(r.AdvanceTime(ctx, time.Millisecond))
	require(r.Cancel(watch))
	result, err = r.Join(ctx, watch)
	require(err)
	fmt.Println(result.CancelRequested, result.Err)
	require(r.Restart(ctx, scenario.Graceful, func(context.Context, scenario.RestartMode) error {
		return nil
	}))
	fmt.Println(r.Observe().Events[len(r.Observe().Events)-1].Occurrence.Operation.Epoch)
	// Output:
	// batch-prepared true
	// 5
	// true context canceled
	// 2
}

func ExampleSafetyCheck() {
	ctx := context.Background()
	r := scenario.New("collector")
	defer r.Teardown(ctx)

	queue := scenario.View{Component: "queue", Name: "depth"}
	check := scenario.SafetyCheck{
		Name: "queue-budget", Trigger: "collected",
		Evidence: scenario.EvidenceRequirement{Views: []scenario.View{queue}},
		Check: func(evidence []scenario.Snapshot) (bool, string) {
			const limit = 2
			depth := evidence[0].Values["depth"]
			return depth <= limit, fmt.Sprintf("depth %d of %d", depth, limit)
		},
	}
	read := func(depth int64) scenario.SnapshotReader {
		return func() (scenario.Snapshot, error) {
			return scenario.Snapshot{Component: queue.Component, View: queue.Name,
				Revision: uint64(depth), Values: map[string]int64{"depth": depth}}, nil
		}
	}
	fmt.Println(check.Evaluate(r.Observe(read(1))).Status)
	if err := r.Register("collect", scenario.Action{Run: func(_ context.Context, op *scenario.Operation, _ string) error {
		return op.Emit("collected")
	}}); err != nil {
		panic(err)
	}
	op, err := r.Start("collect", "A")
	if err != nil {
		panic(err)
	}
	if result, err := r.Join(ctx, op); err != nil || result.Err != nil {
		panic(fmt.Sprintf("collect: %+v, %v", result, err))
	}
	fmt.Println(check.Evaluate(r.Observe(read(1))).Status)
	fmt.Println(check.Evaluate(r.Observe(read(3))).Status)
	// Output:
	// unexercised
	// satisfied
	// violation
}
