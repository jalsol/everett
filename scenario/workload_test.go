package scenario

import (
	"context"
	"testing"
)

func TestWorkloadValidation(t *testing.T) {
	run := func(context.Context, *WorkloadContext) error { return nil }
	for _, workload := range []Workload{
		{},
		{Properties: []Property{{ID: "p", Kind: "unknown"}}, Run: run},
		{Properties: []Property{{ID: "p", Kind: Always}, {ID: "p", Kind: Sometimes}}, Run: run},
		{Properties: []Property{{ID: "p", Kind: Always}, {ID: "p", Kind: Always}}, Run: run},
		{Properties: []Property{{ID: " p ", Kind: Always}}, Run: run},
		{Nodes: []Node{{Name: "n", Run: func(context.Context) error { return nil }}, {Name: "n", Run: func(context.Context) error { return nil }}}, Run: run},
	} {
		if _, err := newWorkloadRun(workload, true, t); err == nil {
			t.Fatalf("workload should be invalid: %+v", workload)
		}
	}
}

func TestWorkloadAssertions(t *testing.T) {
	properties := []Property{
		{ID: "always", Kind: Always},
		{ID: "always-or-unreachable", Kind: AlwaysOrUnreachable},
		{ID: "sometimes", Kind: Sometimes},
		{ID: "reachable", Kind: Reachable},
		{ID: "unreachable", Kind: Unreachable},
	}
	run, err := newWorkloadRun(Workload{Properties: properties, Run: func(context.Context, *WorkloadContext) error { return nil }}, true, t)
	if err != nil {
		t.Fatal(err)
	}
	ctx := &WorkloadContext{run: run}
	ctx.Always("always", false, "first")
	ctx.Always("always", true, "second")
	ctx.AlwaysOrUnreachable("always-or-unreachable", false)
	ctx.Sometimes("sometimes", true)
	ctx.Sometimes("sometimes", false)
	ctx.Reachable("reachable", true)
	ctx.Unreachable("unreachable", true)
	if got := len(run.evaluations); got != 7 {
		t.Fatalf("evaluations = %d, want 7", got)
	}
	for i, evaluation := range run.evaluations {
		if evaluation.Property == "" || evaluation.Kind == "" {
			t.Fatalf("evaluation %d lacks property or kind: %+v", i, evaluation)
		}
	}
	failures := run.finish()
	if len(failures) != 3 {
		t.Fatalf("failures = %v, want always, always-or-unreachable and unreachable", failures)
	}
}

func TestWorkloadContextEvidence(t *testing.T) {
	run, err := newWorkloadRun(Workload{
		Properties: []Property{{ID: "p", Kind: Always}},
		Run:        func(context.Context, *WorkloadContext) error { return nil },
	}, true, t)
	if err != nil {
		t.Fatal(err)
	}
	ctx := &WorkloadContext{run: run}
	_ = ctx.Int(2, 3)
	_ = ctx.Choice([]string{"a", "b"})
	_ = ctx.Bytes(4)
	ctx.Event("started", map[string]string{"record": "A"})
	ctx.SetupComplete()
	ctx.Coverage("point")
	ctx.GuidanceNumber("depth", 3, Higher)
	ctx.GuidanceBool("ok", true, True)
	ctx.GuidanceJSON("state", map[string]int{"x": 1}, Change)
	ctx.PauseFaults()
	ctx.ResumeFaults()
	ctx.AddFaultHook("custom", func() error { return nil })
	if err := run.invalidErr(); err != nil {
		t.Fatal(err)
	}
	if len(run.events) != 2 || !run.events[1].Setup {
		t.Fatalf("events = %+v", run.events)
	}
	if len(run.coverage) != 1 || len(run.guidance) != 3 || len(run.pauses) != 1 || len(run.activeHooks()) != 1 {
		t.Fatalf("missing evidence: %+v", run)
	}
}
