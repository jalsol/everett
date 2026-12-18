package testprotocol

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestWorkloadRequestRejectsInvalidMessages(t *testing.T) {
	valid := WorkloadRequest{
		Version:    WorkloadVersion,
		Test:       "TestWorkload",
		Mode:       ModeSearch,
		Properties: []Property{{ID: "p", Kind: "always"}},
		Decisions:  []Decision{{Kind: InputInt, Min: 1, Max: 3, Int: 2}},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid request: %v", err)
	}
	cases := []WorkloadRequest{
		{Version: 2, Test: "TestWorkload", Mode: ModeSearch},
		{Version: WorkloadVersion, Mode: ModeSearch},
		{Version: WorkloadVersion, Test: "Test/Sub", Mode: ModeSearch},
		{Version: WorkloadVersion, Test: "TestWorkload"},
		{Version: WorkloadVersion, Test: "TestWorkload", Mode: "unknown"},
		{Version: WorkloadVersion, Test: "TestWorkload", Mode: ModeSearch, Properties: []Property{{ID: "", Kind: "always"}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Mode: ModeSearch, Properties: []Property{{ID: "p", Kind: "unknown"}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Mode: ModeSearch, Properties: []Property{{ID: "p", Kind: "always"}, {ID: "p", Kind: "always"}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Mode: ModeSearch, Properties: []Property{{ID: "p", Kind: "always"}, {ID: "p", Kind: "sometimes"}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Mode: ModeSearch, Decisions: []Decision{{Kind: "unknown"}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Mode: ModeSearch, Decisions: []Decision{{Kind: InputInt, Min: 3, Max: 1, Int: 2}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Mode: ModeSearch, Decisions: []Decision{{Kind: InputChoice, Options: []string{"a"}, Choice: "b"}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Mode: ModeSearch, Decisions: []Decision{{Kind: InputBytes, MaxBytes: 2, Bytes: []byte{1, 2, 3}}}},
	}
	for i, request := range cases {
		if err := request.Validate(); err == nil {
			t.Fatalf("case %d should be invalid: %+v", i, request)
		}
	}
	data, err := json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte(` {"extra":true}`)...)
	if _, err := DecodeWorkloadRequest(data); err == nil {
		t.Fatal("request with a second JSON value was accepted")
	}
	oversized := bytes.Repeat([]byte{' '}, MaxWorkloadRequestBytes+1)
	if _, err := DecodeWorkloadRequest(oversized); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized request: %v", err)
	}
}

func TestWorkloadResponseRejectsInvalidMessages(t *testing.T) {
	valid := WorkloadResponse{
		Version:     WorkloadVersion,
		Test:        "TestWorkload",
		Properties:  []Property{{ID: "p", Kind: "always"}},
		Evaluations: []Evaluation{{Property: "p", Kind: "always", Condition: true}},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid response: %v", err)
	}
	cases := []WorkloadResponse{
		{Version: 2, Test: "TestWorkload"},
		{Version: WorkloadVersion},
		{Version: WorkloadVersion, Test: "Test/Sub"},
		{Version: WorkloadVersion, Test: "TestWorkload", Evaluations: []Evaluation{{Property: "missing", Kind: "always"}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Properties: []Property{{ID: "p", Kind: "always"}}, Evaluations: []Evaluation{{Property: "p", Kind: "sometimes"}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Properties: []Property{{ID: "p", Kind: "always"}}, Events: []LifecycleEvent{{Name: ""}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Coverage: []CoveragePoint{{Name: ""}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Guidance: []GuidanceValue{{Name: "g", Kind: "number", Direction: "higher", Number: 1}, {Name: "", Kind: "number", Direction: "higher"}}},
		{Version: WorkloadVersion, Test: "TestWorkload", Pauses: []FaultPause{{StartNS: 2, EndNS: 1}}},
	}
	for i, response := range cases {
		if err := response.Validate(); err == nil {
			t.Fatalf("case %d should be invalid: %+v", i, response)
		}
	}
	data, _ := json.Marshal(valid)
	truncated := data[:len(data)/2]
	if _, err := DecodeWorkloadResponse(truncated); err == nil {
		t.Fatal("truncated response was accepted")
	}
	if _, err := DecodeWorkloadResponse(bytes.Repeat([]byte{' '}, MaxWorkloadResponseBytes+1)); err == nil {
		t.Fatal("oversized response was accepted")
	}
}

func TestMarkedWorkloadResponseFrames(t *testing.T) {
	response := WorkloadResponse{
		Version:     WorkloadVersion,
		Test:        "TestWorkload",
		Properties:  []Property{{ID: "p", Kind: "found"}},
		Evaluations: []Evaluation{{Property: "p", Kind: "found", Condition: true}},
	}
	// A "found" kind is intentionally invalid.
	if frame, err := FrameWorkloadResponse(response); err == nil {
		t.Fatalf("invalid kind framed: %s", frame)
	}
	response.Properties[0].Kind = "always"
	response.Evaluations[0].Kind = "always"
	frame, err := FrameWorkloadResponse(response)
	if err != nil {
		t.Fatal(err)
	}
	got, err := MarkedWorkloadResponse(append([]byte("noise\n"), frame...))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Properties, response.Properties) || len(got.Evaluations) != 1 {
		t.Fatalf("decoded frame: %+v", got)
	}
	data, _ := EncodeWorkloadResponse(response)
	marked := append(append([]byte{}, WorkloadResponseMarker...), []byte(base64.StdEncoding.EncodeToString(data))...)
	if _, err := MarkedWorkloadResponse(append(marked, '\n')); err != nil {
		t.Fatal(err)
	}
	if got, err := MarkedWorkloadResponse([]byte(`{"msg":"` + string(marked) + `"}`)); err != nil || len(got.Evaluations) != 1 {
		t.Fatalf("JSON log frame: %+v, %v", got, err)
	}
	if _, err := MarkedWorkloadResponse(append(append(append([]byte{}, marked...), '\n'), marked...)); err == nil {
		t.Fatal("multiple frames were accepted")
	}
	if _, err := MarkedWorkloadResponse([]byte(WorkloadResponseMarker + "not-base64\n")); err == nil {
		t.Fatal("truncated base64 frame was accepted")
	}
	if _, err := MarkedWorkloadResponse([]byte("no frame\n")); err == nil {
		t.Fatal("missing frame was accepted")
	}
	if _, err := MarkedWorkloadResponse([]byte(WorkloadResponseMarker + base64.StdEncoding.EncodeToString(data[:len(data)/2]) + "\n")); err == nil {
		t.Fatal("truncated JSON frame was accepted")
	}
}

func TestWorkloadDecisionGenerationAndMutation(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 2))
	kinds := []Decision{
		GenerateDecision(InputInt, -5, 5, nil, 0, rng),
		GenerateDecision(InputChoice, 0, 0, []string{"a", "b"}, 0, rng),
		GenerateDecision(InputBytes, 0, 0, nil, 6, rng),
	}
	for i := range kinds {
		if err := kinds[i].Validate(); err != nil {
			t.Fatal(err)
		}
		mutated := MutateDecision(kinds[i], rng)
		if err := mutated.Validate(); err != nil {
			t.Fatalf("mutated decision: %v", err)
		}
		if mutated.Kind != kinds[i].Kind {
			t.Fatalf("kind changed: %+v", mutated)
		}
	}
	fullRange := Decision{Kind: InputInt, Min: math.MinInt64, Max: math.MaxInt64, Int: math.MinInt64}
	if err := fullRange.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := MutateDecision(fullRange, rng).Validate(); err != nil {
		t.Fatalf("full-range int mutation: %v", err)
	}
}

func TestFaultProfileValidation(t *testing.T) {
	valid := FaultProfile{
		Version: FaultProfileVersion,
		Classes: []FaultClass{
			{Class: FaultNetworkPartition, Targets: []string{"10.0.0.1->10.0.0.2"}, Rate: 0.5, MinDurationNS: 1, MaxDurationNS: 2},
			{Class: FaultNodeCrash, Targets: []string{"node-1"}},
			{Class: FaultFilesystemReadOnly, Targets: []string{"node-1"}, Rate: 1},
			{Class: FaultHook, Targets: []string{"custom"}},
		},
	}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := valid.ValidateFeatures([]string{"rt", "fs", "net"}); err != nil {
		t.Fatal(err)
	}
	for _, class := range []string{FaultNetworkPartition, FaultNetworkLoss, FaultNetworkDelay} {
		profile := FaultProfile{Version: FaultProfileVersion, Classes: []FaultClass{{Class: class, Targets: []string{"10.0.0.1->10.0.0.2"}}}}
		if err := profile.ValidateFeatures([]string{"rt"}); err == nil || !strings.Contains(err.Error(), "net") {
			t.Fatalf("%s accepted without net: %v", class, err)
		}
	}
	for _, class := range []string{FaultFilesystemCrash, FaultFilesystemReadOnly, FaultFilesystemSync} {
		profile := FaultProfile{Version: FaultProfileVersion, Classes: []FaultClass{{Class: class, Targets: []string{"node-1"}}}}
		if err := profile.ValidateFeatures([]string{"rt"}); err == nil || !strings.Contains(err.Error(), "fs") {
			t.Fatalf("%s accepted without fs: %v", class, err)
		}
	}
	for i, profile := range []FaultProfile{
		{Version: 2},
		{Version: FaultProfileVersion, Classes: []FaultClass{{Class: "unknown"}}},
		{Version: FaultProfileVersion, Classes: []FaultClass{{Class: FaultHook}, {Class: FaultHook}}},
		{Version: FaultProfileVersion, Classes: []FaultClass{{Class: FaultNetworkDelay, Targets: []string{"10.0.0.1->10.0.0.2"}, Rate: 2}}},
		{Version: FaultProfileVersion, Classes: []FaultClass{{Class: FaultNetworkDelay, Targets: []string{"bad"}}}},
		{Version: FaultProfileVersion, Classes: []FaultClass{{Class: FaultNodeStop}}},
		{Version: FaultProfileVersion, Classes: []FaultClass{{Class: FaultFilesystemSync, Targets: []string{"n"}, FailProbability: -1}}},
	} {
		if err := profile.Validate(); err == nil {
			t.Fatalf("case %d should be invalid: %+v", i, profile)
		}
	}
	if _, err := DecodeFaultProfile([]byte(`{"version":1,"classes":[{"class":"hook"}],"extra":1}`)); err == nil {
		t.Fatal("unknown field was accepted")
	}
	if _, err := DecodeFaultProfile(bytes.Repeat([]byte{' '}, MaxFaultProfileBytes+1)); err == nil {
		t.Fatal("oversized profile was accepted")
	}
	if valid.Digest() == (FaultProfile{Version: FaultProfileVersion}).Digest() {
		t.Fatal("profile digest did not change with profile")
	}
}

func TestPairedCrashProfile(t *testing.T) {
	profile := FaultProfile{Version: FaultProfileVersion, Classes: []FaultClass{{Class: FaultFilesystemCrashRestart, Targets: []string{"store"}}}}
	if err := profile.ValidateFeatures([]string{"rt"}); err == nil {
		t.Fatal("accepted filesystem outage without fs")
	}
	class := &profile.Classes[0]
	class.Class = FaultNodeCrashRestart
	if err := profile.ValidateFeatures([]string{"rt"}); err != nil {
		t.Fatal(err)
	}
	class.MaxDurationNS = 10
	if err := profile.Validate(); err == nil {
		t.Fatal("accepted potentially zero downtime")
	}
	class.MinDurationNS = 5
	class.Targets = nil
	if err := profile.Validate(); err == nil {
		t.Fatal("accepted outage without a target")
	}
}

func TestCrashCheckValidation(t *testing.T) {
	r := WorkloadResponse{Version: WorkloadVersion, Test: "TestStore", Properties: []Property{{ID: "p", Kind: "always"}},
		CrashChecks: []CrashCheck{{Node: "store", MaxStates: 2, Checked: 1, Exhausted: true}},
		Evaluations: []Evaluation{{Property: "p", Kind: "always", Checkpoint: 1, State: 1}}}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	r.CrashChecks[0].Exhausted = false
	if r.Validate() == nil {
		t.Fatal("partial result below budget")
	}
	r.CrashChecks[0].Exhausted = true
	r.Evaluations[0].State = 2
	if r.Validate() == nil {
		t.Fatal("state outside checked range")
	}
	r.Evaluations[0].Checkpoint = 0
	if r.Validate() == nil {
		t.Fatal("state without checkpoint")
	}
}

func TestAutoEvidenceValidation(t *testing.T) {
	plan := AutoPlan{Target: 1, MaxPoints: 3, MaxStates: 4}
	req := WorkloadRequest{Version: WorkloadVersion, Mode: ModeSearch, Test: "TestAuto", Features: []string{"rt"}, Auto: &plan}
	if req.Validate() == nil {
		t.Fatal("accepted missing fs")
	}
	req.Features = append(req.Features, "fs")
	if err := req.Validate(); err != nil {
		t.Fatal(err)
	}
	resp := WorkloadResponse{Version: WorkloadVersion, Test: req.Test,
		Auto: &AutoTrace{Plan: plan, Points: []Mutation{{Node: "db", Operation: "Sync", Site: "db.go:3:1"}}}}
	if resp.Validate() == nil {
		t.Fatal("accepted target without checkpoint")
	}
	resp.CrashChecks = []CrashCheck{{Node: "db", Checked: 1, MaxStates: 4, Exhausted: true}}
	if err := resp.Validate(); err != nil {
		t.Fatal(err)
	}
	resp.Auto.Points[0].Node = "other"
	if resp.Validate() == nil {
		t.Fatal("accepted wrong node")
	}
}
