package scenario

import (
	"context"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jalsol/everett/internal/testprotocol"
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

func TestWorkloadPlainGoTest(t *testing.T) {
	RunWorkload(t, Workload{
		Properties: []Property{{ID: "value", Kind: Always}},
		Run: func(_ context.Context, ctx *WorkloadContext) error {
			ctx.Always("value", true)
			return nil
		},
	})
}

func TestWorkloadPlatformHandler(t *testing.T) {
	workload := Workload{
		Properties: []Property{{ID: "value", Kind: Always}},
		Run: func(_ context.Context, ctx *WorkloadContext) error {
			ctx.SetupComplete()
			ctx.Event("tested", map[string]string{"value": "1"})
			ctx.Always("value", true)
			ctx.Coverage("tested")
			ctx.GuidanceNumber("depth", 4, Higher)
			return nil
		},
	}
	request := testprotocol.WorkloadRequest{
		Version: testprotocol.WorkloadVersion, Test: "TestWorkloadPlatformHandler",
		Mode: testprotocol.ModeSearch,
	}
	response, err := executeWorkloadPlatform(context.Background(), workload, request)
	if err != nil {
		t.Fatal(err)
	}
	if response.Invalid != "" || len(response.Evaluations) != 1 || len(response.Events) != 2 ||
		len(response.Coverage) != 1 || len(response.Guidance) != 1 {
		t.Fatalf("platform evidence: %+v", response)
	}
	local, err := newWorkloadRun(workload, true, t)
	if err != nil {
		t.Fatal(err)
	}
	if err := workload.Run(context.Background(), &WorkloadContext{run: local}); err != nil {
		t.Fatal(err)
	}
	if len(local.evaluations) != len(response.Evaluations) ||
		local.evaluations[0].Property != response.Evaluations[0].Property ||
		local.evaluations[0].Condition != response.Evaluations[0].Condition ||
		len(local.events) != len(response.Events) ||
		len(local.coverage) != len(response.Coverage) ||
		len(local.guidance) != len(response.Guidance) {
		t.Fatalf("local evidence %+v differs from platform %+v", local, response)
	}
}

func TestInputTapeRecordAndReplay(t *testing.T) {
	decisions := []testprotocol.Decision{
		{Kind: testprotocol.InputInt, Min: 1, Max: 5, Int: 4},
		{Kind: testprotocol.InputChoice, Options: []string{"a", "b"}, Choice: "b"},
		{Kind: testprotocol.InputBytes, MaxBytes: 4, Bytes: []byte{1, 2}},
	}
	workload := Workload{Run: func(_ context.Context, ctx *WorkloadContext) error {
		if got := ctx.Int(1, 5); got != 4 {
			t.Errorf("int = %d", got)
		}
		if got := ctx.Choice([]string{"a", "b"}); got != "b" {
			t.Errorf("choice = %q", got)
		}
		if got := ctx.Bytes(4); !slices.Equal(got, []byte{1, 2}) {
			t.Errorf("bytes = %v", got)
		}
		return nil
	}}
	request := testprotocol.WorkloadRequest{
		Version: testprotocol.WorkloadVersion, Test: "TestInputTapeRecordAndReplay",
		Mode: testprotocol.ModeReplay, Decisions: decisions,
	}
	response, err := executeWorkloadPlatform(context.Background(), workload, request)
	if err != nil || response.Invalid != "" {
		t.Fatalf("response: %+v, %v", response, err)
	}
	if !reflect.DeepEqual(response.Decisions, decisions) {
		t.Fatalf("decisions = %+v, want %+v", response.Decisions, decisions)
	}
}

func TestInputTapeBootstrapAndEnvironmentIndependence(t *testing.T) {
	workload := Workload{Run: func(_ context.Context, ctx *WorkloadContext) error {
		ctx.Int(1, 100)
		ctx.Choice([]string{"left", "right"})
		ctx.Bytes(8)
		return nil
	}}
	run := func(seed int64, inputSeed uint64) testprotocol.WorkloadResponse {
		request := testprotocol.WorkloadRequest{
			Version: testprotocol.WorkloadVersion, Test: "TestInputTapeBootstrapAndEnvironmentIndependence",
			Mode: testprotocol.ModeSearch, Seed: seed, InputSeed: inputSeed,
		}
		response, err := executeWorkloadPlatform(context.Background(), workload, request)
		if err != nil || response.Invalid != "" {
			t.Fatalf("response: %+v, %v", response, err)
		}
		return response
	}
	first, second := run(1, 7), run(999, 7)
	if !reflect.DeepEqual(first.Decisions, second.Decisions) {
		t.Fatalf("environment seed changed inputs: %+v / %+v", first.Decisions, second.Decisions)
	}
	if len(first.Decisions) != 3 {
		t.Fatalf("generated %d decisions, want 3", len(first.Decisions))
	}
	for i, decision := range first.Decisions {
		if err := decision.Validate(); err != nil {
			t.Fatalf("generated decision %d: %v", i, err)
		}
	}
}

func TestInputTapeSequenceChangesAndExhaustion(t *testing.T) {
	requestThree := func(_ context.Context, ctx *WorkloadContext) error {
		ctx.Int(1, 3)
		ctx.Int(1, 3)
		ctx.Int(1, 3)
		return nil
	}
	requestTwo := func(_ context.Context, ctx *WorkloadContext) error {
		ctx.Int(1, 3)
		ctx.Int(1, 3)
		return nil
	}
	workload := Workload{Run: requestThree}
	two := []testprotocol.Decision{
		{Kind: testprotocol.InputInt, Min: 1, Max: 3, Int: 1},
		{Kind: testprotocol.InputInt, Min: 1, Max: 3, Int: 2},
	}
	request := testprotocol.WorkloadRequest{Version: testprotocol.WorkloadVersion, Test: "TestInputTapeSequenceChangesAndExhaustion",
		Mode: testprotocol.ModeSearch, Decisions: two}
	response, err := executeWorkloadPlatform(context.Background(), workload, request)
	if err != nil || response.Invalid != "" || len(response.Decisions) != 3 {
		t.Fatalf("search tail: %+v, %v", response, err)
	}
	three := append(slices.Clone(two), testprotocol.Decision{Kind: testprotocol.InputInt, Min: 1, Max: 3, Int: 3})
	request.Mode, request.Decisions = testprotocol.ModeSearch, three
	workload = Workload{Run: requestTwo}
	response, err = executeWorkloadPlatform(context.Background(), workload, request)
	if err != nil || response.Invalid != "" || len(response.Decisions) != 2 {
		t.Fatalf("shorter consumption: %+v, %v", response, err)
	}
	workload = Workload{Run: requestThree}
	four := append(slices.Clone(three), testprotocol.Decision{Kind: testprotocol.InputInt, Min: 1, Max: 3, Int: 1})
	request.Mode, request.Decisions = testprotocol.ModeReplay, four
	if response, _ = executeWorkloadPlatform(context.Background(), workload, request); response.Invalid == "" {
		t.Fatal("replay accepted an unused decision")
	}
	request.Decisions = two
	if response, _ = executeWorkloadPlatform(context.Background(), workload, request); !strings.Contains(response.Invalid, "exhausted") {
		t.Fatalf("replay exhaustion: %+v", response)
	}
}

func TestInputDecisionMutation(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 1))
	decisions := []testprotocol.Decision{
		testprotocol.GenerateDecision(testprotocol.InputInt, -3, 7, nil, 0, rng),
		testprotocol.GenerateDecision(testprotocol.InputChoice, 0, 0, []string{"a", "b", "c"}, 0, rng),
		testprotocol.GenerateDecision(testprotocol.InputBytes, 0, 0, nil, 5, rng),
	}
	for i := 0; i < 200; i++ {
		decision := decisions[i%len(decisions)]
		mutated := testprotocol.MutateDecision(decision, rng)
		if err := mutated.Validate(); err != nil {
			t.Fatalf("mutation %d: %v", i, err)
		}
		if mutated.Kind != decision.Kind {
			t.Fatalf("mutation changed kind: %+v", mutated)
		}
	}
}

func TestFaultProfileRejectedBeforeWorkload(t *testing.T) {
	called := false
	workload := Workload{
		Properties: []Property{{ID: "p", Kind: Always}},
		Run: func(context.Context, *WorkloadContext) error {
			called = true
			return nil
		},
	}
	profile := testprotocol.FaultProfile{
		Version: testprotocol.FaultProfileVersion,
		Classes: []testprotocol.FaultClass{{Class: testprotocol.FaultNetworkPartition, Targets: []string{"10.0.0.1->10.0.0.2"}}},
	}
	request := testprotocol.WorkloadRequest{
		Version: testprotocol.WorkloadVersion, Test: "TestFaultProfileRejectedBeforeWorkload",
		Mode: testprotocol.ModeSearch, Features: []string{"rt"}, FaultProfile: &profile,
	}
	response, err := executeWorkloadPlatform(context.Background(), workload, request)
	if err != nil || response.Invalid == "" || !strings.Contains(response.Invalid, "net") {
		t.Fatalf("unsupported feature profile: %+v, %v", response, err)
	}
	if called {
		t.Fatal("workload ran after an unsupported profile")
	}
	request.Features = []string{"rt", "net"}
	request.FaultProfile = &testprotocol.FaultProfile{
		Version: testprotocol.FaultProfileVersion,
		Classes: []testprotocol.FaultClass{{Class: testprotocol.FaultNodeStop, Targets: []string{"missing"}}},
	}
	response, err = executeWorkloadPlatform(context.Background(), workload, request)
	if err != nil || response.Invalid == "" || !strings.Contains(response.Invalid, "declared") {
		t.Fatalf("undeclared node target: %+v, %v", response, err)
	}
}

func TestPropertyCatalogConflictRejectedBeforeRun(t *testing.T) {
	called := false
	workload := Workload{
		Properties: []Property{{ID: "p", Kind: Always}},
		Run: func(context.Context, *WorkloadContext) error {
			called = true
			return nil
		},
	}
	request := testprotocol.WorkloadRequest{
		Version: testprotocol.WorkloadVersion, Test: "TestPropertyCatalogConflictRejectedBeforeRun",
		Mode:       testprotocol.ModeSearch,
		Properties: []testprotocol.Property{{ID: "p", Kind: "sometimes"}},
	}
	response, err := executeWorkloadPlatform(context.Background(), workload, request)
	if err != nil || response.Invalid == "" || !strings.Contains(response.Invalid, "catalog") {
		t.Fatalf("catalog conflict: %+v, %v", response, err)
	}
	if called {
		t.Fatal("workload ran with a conflicting property catalog")
	}
}

func TestDocumentedWorkloadExample(t *testing.T) {
	RunWorkload(t, Workload{
		Properties: []Property{
			{ID: "positive", Kind: Always},
			{ID: "saw-positive", Kind: Sometimes},
			{ID: "empty-cart", Kind: Unreachable},
		},
		Run: func(_ context.Context, ctx *WorkloadContext) error {
			value := ctx.Int(1, 10)
			ctx.Always("positive", value > 0)
			ctx.Sometimes("saw-positive", value > 5)
			if value == 0 {
				ctx.Unreachable("empty-cart", true)
			}
			return nil
		},
	})
}
