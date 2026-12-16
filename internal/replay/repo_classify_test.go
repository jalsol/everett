//go:build !sim

package replay

import (
	"strings"
	"testing"
)

func TestClassifyRepoHTTPEvidence(t *testing.T) {
	target := RepoTarget{
		Origin: RepoApplication, Package: "example.com/app", Name: "main",
		ID: "application|example.com/app|main",
	}
	caseData := RepoCaseData{Kind: "http", Seed: 1, HTTP: &RepoHTTPCase{}}
	response := func(events []RepoEvent) *RepoWorkerResponse {
		return &RepoWorkerResponse{
			Version: repoWorkerProtocol, Kind: "http", Seed: 1,
			HTTP: &RepoHTTPResult{
				Startup:  "ready",
				Requests: []RepoRequestResult{{Method: "GET", Path: "/x", Status: 500}},
				Events:   events,
			},
		}
	}
	outcome := repoRunOutcome{Failed: false, BuildDigest: "build", ReplayRevision: "rev"}
	panicResult := classifyRepoAttempt(target, caseData, outcome, response([]RepoEvent{
		{Kind: "entry", Route: "GET /x"}, {Kind: "panic", Route: "GET /x", Value: "boom"},
	}), nil)
	if panicResult.Status != "completed" || len(panicResult.Failures) != 1 ||
		panicResult.Failures[0].Origin != RepoApplication || panicResult.Failures[0].Class != "panic" ||
		panicResult.Failures[0].Signature != "GET /x|boom" {
		t.Fatalf("panic evidence: %+v", panicResult)
	}
	plain := classifyRepoAttempt(target, caseData, outcome, response([]RepoEvent{{Kind: "entry", Route: "GET /x"}}), nil)
	if plain.Status != "completed" || len(plain.Failures) != 0 {
		t.Fatalf("plain 500 became a finding: %+v", plain)
	}
	rejected := classifyRepoAttempt(target, caseData, outcome, response(nil), nil)
	if rejected.Status != "completed" || len(rejected.Failures) != 0 || len(rejected.Events) != 0 {
		t.Fatalf("middleware rejection became a finding: %+v", rejected)
	}
	timeout := classifyRepoAttempt(target, caseData, outcome, &RepoWorkerResponse{
		Version: repoWorkerProtocol, Kind: "http", Seed: 1,
		HTTP: &RepoHTTPResult{Startup: "timeout", Error: "listener readiness timed out"},
	}, nil)
	if timeout.Status != "blocked" || !strings.Contains(timeout.Reason, "timed out") {
		t.Fatalf("startup timeout: %+v", timeout)
	}
}

func TestClassifyRepoFailureClasses(t *testing.T) {
	app := RepoTarget{Origin: RepoApplication, ID: "application|example.com/app|main"}
	caseData := RepoCaseData{Kind: "http", Seed: 1, HTTP: &RepoHTTPCase{}}
	fatal := classifyRepoAttempt(app, caseData, repoRunOutcome{
		Failed: true, WorkerLost: true, ProcessError: "exit status 1",
		Stderr: "fatal error: concurrent map writes\n",
	}, nil, nil)
	if fatal.Status != "completed" || len(fatal.Failures) != 1 ||
		fatal.Failures[0].Class != "runtime-fatal" {
		t.Fatalf("runtime fatal: %+v", fatal)
	}
	deadlock := classifyRepoAttempt(app, caseData, repoRunOutcome{
		Failed: true, Stderr: "fatal error: all goroutines are asleep - deadlock!\n",
	}, nil, nil)
	if deadlock.Status != "completed" || len(deadlock.Failures) != 1 ||
		deadlock.Failures[0].Class != "deadlock" {
		t.Fatalf("deadlock: %+v", deadlock)
	}
	timeout := classifyRepoAttempt(app, caseData, repoRunOutcome{TimedOut: true}, nil, nil)
	if timeout.Status != "incomplete" || !strings.Contains(timeout.Reason, "timed out") {
		t.Fatalf("worker timeout: %+v", timeout)
	}
	lost := classifyRepoAttempt(app, caseData, repoRunOutcome{
		WorkerLost: true, ProcessError: "signal: killed",
	}, nil, nil)
	if lost.Status != "incomplete" || !strings.Contains(lost.Reason, "unexplained worker loss") {
		t.Fatalf("unexplained worker loss: %+v", lost)
	}
	harness := classifyRepoAttempt(app, caseData, repoRunOutcome{}, &RepoWorkerResponse{
		Version: repoWorkerProtocol, Kind: "http", Seed: 1, Invalid: "bad request",
	}, nil)
	if harness.Status != "incomplete" || !strings.Contains(harness.Reason, "harness error") {
		t.Fatalf("harness error: %+v", harness)
	}
	missing := classifyRepoAttempt(app, caseData, repoRunOutcome{Failed: true, Err: "test failed"}, nil, errMissingFrame{})
	if missing.Status != "incomplete" {
		t.Fatalf("missing frame: %+v", missing)
	}
}

type errMissingFrame struct{}

func (errMissingFrame) Error() string { return "missing repository response frame" }

func TestClassifyRepoComponentAndTestOrigins(t *testing.T) {
	component := RepoTarget{
		Origin: RepoComponent, Package: "example.com/calc", Name: "Divide",
		ID: "component|example.com/calc|Divide",
	}
	caseData := RepoCaseData{Kind: "call", Seed: 1, Call: &RepoCallCase{Name: "Divide"}}
	result := classifyRepoAttempt(component, caseData, repoRunOutcome{}, &RepoWorkerResponse{
		Version: repoWorkerProtocol, Kind: "call", Seed: 1,
		Calls: []RepoCallResult{{Name: "Divide", Panic: "runtime error: integer divide by zero"}},
	}, nil)
	if result.Status != "completed" || len(result.Failures) != 1 ||
		result.Failures[0].Origin != RepoComponent || result.Failures[0].Class != "panic" {
		t.Fatalf("component panic: %+v", result)
	}
	test := RepoTarget{
		Origin: RepoTest, Package: "example.com/plain", Name: "TestFail",
		ID: "test|example.com/plain|TestFail",
	}
	testCase := RepoCaseData{Kind: "test", Seed: 1, Test: "TestFail"}
	log := []byte("== RUN TestFail (seed 1)\n" +
		`{"level":"ERROR","msg":"intentional failure","method":"t.Fatal","source":{"file":"/tmp/plain_test.go","line":15}}` + "\n" +
		"--- FAIL: TestFail (0.00s simulated)\n")
	failed := classifyRepoAttempt(test, testCase, repoRunOutcome{Failed: true, Log: log, Err: "test failed"}, nil, nil)
	if failed.Status != "completed" || len(failed.Failures) != 1 ||
		failed.Failures[0].Origin != RepoTest || failed.Failures[0].Class != "test-failure" ||
		!strings.Contains(failed.Failures[0].Signature, "plain_test.go:15: intentional failure") {
		t.Fatalf("test failure: %+v", failed)
	}
	skipped := classifyRepoAttempt(test, testCase, repoRunOutcome{Log: []byte("--- SKIP: TestFail (0.00s simulated)\n")}, nil, nil)
	if skipped.Status != "skipped" {
		t.Fatalf("test skip: %+v", skipped)
	}
	fatal := classifyRepoAttempt(test, testCase, repoRunOutcome{Failed: true, Log: []byte("fatal error: concurrent map writes\n")}, nil, nil)
	if len(fatal.Failures) != 1 || fatal.Failures[0].Class != "runtime-fatal" {
		t.Fatalf("test runtime fatal: %+v", fatal)
	}
}

func TestClassifyRepoTestAttemptIgnoresDiagnosticsFromPassingTests(t *testing.T) {
	target := RepoTarget{
		Origin: RepoTest, Package: "example.com/plain", Name: "TestOkay",
		ID: "test|example.com/plain|TestOkay",
	}
	caseData := RepoCaseData{Kind: "test", Seed: 1, Test: "TestOkay"}
	for _, text := range []string{
		"panic: example",
		"fatal error: example",
		"fatal error: all goroutines are asleep - deadlock!",
	} {
		result := classifyRepoAttempt(target, caseData, repoRunOutcome{Log: []byte(text + "\n")}, nil, nil)
		if result.Status != "completed" || len(result.Failures) != 0 {
			t.Fatalf("passing test log %q became a finding: %+v", text, result)
		}
	}
}

func TestClassifyRepoHTTPIgnoresDiagnosticsFromCompletedRuns(t *testing.T) {
	target := RepoTarget{
		Origin: RepoApplication, Package: "example.com/app", Name: "main",
		ID: "application|example.com/app|main",
	}
	caseData := RepoCaseData{Kind: "http", Seed: 1, HTTP: &RepoHTTPCase{}}
	result := classifyRepoAttempt(target, caseData, repoRunOutcome{Stderr: "panic: example\n"}, &RepoWorkerResponse{
		Version: repoWorkerProtocol, Kind: "http", Seed: 1,
		HTTP: &RepoHTTPResult{Startup: "ready", Requests: []RepoRequestResult{{Method: "GET", Path: "/x", Status: 200}}},
	}, nil)
	if result.Status != "completed" || len(result.Failures) != 0 {
		t.Fatalf("completed application run log became a finding: %+v", result)
	}
}

func TestRepoRuntimeDiagnosticIgnoresRecoveredHTTPPanic(t *testing.T) {
	text := "http: panic serving 10.0.0.1:1234: boom\npanic({0x123?, 0x456?})\n"
	if class, _, _, ok := repoRuntimeDiagnostic(text); ok {
		t.Fatalf("recovered HTTP panic became %q", class)
	}
	if class, _, _, ok := repoRuntimeDiagnostic("fatal error: concurrent map writes"); !ok || class != "runtime-fatal" {
		t.Fatalf("runtime fatal was not classified: %q %v", class, ok)
	}
	if class, _, _, ok := repoRuntimeDiagnostic("all goroutines are asleep - deadlock!"); !ok || class != "deadlock" {
		t.Fatalf("deadlock was not classified: %q %v", class, ok)
	}
	if !containsRepoFailure([]repoFailure{{Origin: RepoTest, Target: "t", Class: "test-failure", Signature: "x"}},
		repoFailure{Origin: RepoTest, Target: "t", Class: "test-failure", Signature: "x"}) {
		t.Fatal("matching failure was not found")
	}
	if containsRepoFailure([]repoFailure{{Origin: RepoTest, Target: "t", Class: "test-failure", Signature: "x"}},
		repoFailure{Origin: RepoTest, Target: "t", Class: "test-failure", Signature: "y"}) {
		t.Fatal("divergent failure matched")
	}
}
