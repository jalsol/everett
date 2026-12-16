package scenario

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jalsol/everett/internal/testprotocol"
)

// TestAction is an operation Everett can order. It runs once per test.
// After lists actions that must return successfully before it can run.
type TestAction struct {
	Name  string
	After []string
	Run   func(context.Context) error
}

// TestPlan describes the operations and the check to run after all operations
// finish. A Check error is a property violation. An action error means the
// schedule could not be evaluated.
type TestPlan struct {
	Actions []TestAction
	Check   func(context.Context) error
}

// RunTest registers a plan in a top-level Go test. Ordinary go test runs one
// legal order. Everett runs the test from scratch for each order it explores.
func RunTest(t *testing.T, plan TestPlan) {
	t.Helper()
	actions, err := testActions(plan)
	if err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	requestPath := os.Getenv(testprotocol.RequestEnv)
	responsePath := os.Getenv(testprotocol.ResponseEnv)
	if requestPath == "" && responsePath == "" {
		result := runTestPlan(ctx, plan, actions, nil)
		switch {
		case result.Invalid != "":
			t.Fatal(result.Invalid)
		case result.Failed:
			t.Fatal(result.Failure)
		}
		return
	}
	if requestPath == "" || responsePath == "" {
		t.Fatal("Everett test requires both a request and a response path")
	}

	data, err := os.ReadFile(requestPath)
	if err != nil {
		t.Fatal(err)
	}
	var request testprotocol.Request
	if err := json.Unmarshal(data, &request); err != nil {
		t.Fatal(err)
	}
	result := runTestPlan(ctx, plan, actions, &request)
	result.Test = t.Name()
	data, err = json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	output, err := os.OpenFile(responsePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatalf("write Everett response (call RunTest once): %v", err)
	}
	_, writeErr := output.Write(data)
	closeErr := output.Close()
	if writeErr != nil {
		t.Fatal(writeErr)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
}

func testActions(plan TestPlan) (map[string]TestAction, error) {
	if len(plan.Actions) < 1 || len(plan.Actions) > testprotocol.MaxActions || plan.Check == nil {
		return nil, fmt.Errorf("Everett test needs 1 to %d actions and a check", testprotocol.MaxActions)
	}
	actions := make(map[string]TestAction, len(plan.Actions))
	for _, action := range plan.Actions {
		if action.Name == "" || strings.TrimSpace(action.Name) != action.Name ||
			strings.ContainsAny(action.Name, "/\r\n\t") || action.Run == nil {
			return nil, fmt.Errorf("invalid Everett action %q", action.Name)
		}
		if _, exists := actions[action.Name]; exists {
			return nil, fmt.Errorf("duplicate Everett action %q", action.Name)
		}
		actions[action.Name] = action
	}
	for _, action := range plan.Actions {
		for _, after := range action.After {
			if _, exists := actions[after]; !exists {
				return nil, fmt.Errorf("Everett action %q depends on unknown action %q", action.Name, after)
			}
		}
	}
	return actions, nil
}

func runTestPlan(ctx context.Context, plan TestPlan, actions map[string]TestAction, request *testprotocol.Request) testprotocol.Response {
	var result testprotocol.Response
	done := make(map[string]bool, len(actions))
	for len(done) < len(actions) {
		var options []string
		for _, action := range plan.Actions {
			if !done[action.Name] && !slices.ContainsFunc(action.After, func(name string) bool { return !done[name] }) {
				options = append(options, action.Name)
			}
		}
		if len(options) == 0 {
			result.Invalid = "Everett action dependencies contain a cycle"
			return result
		}
		slices.Sort(options)
		step := testprotocol.Step{Options: options, Chosen: options[0]}
		if request != nil {
			i := len(result.Steps)
			if i == len(request.Choices) {
				if request.Frontier {
					result.Steps = append(result.Steps, testprotocol.Step{Options: options})
					result.Frontier = true
				} else {
					result.Invalid = "saved order ends before all actions complete"
				}
				return result
			}
			step.Chosen = request.Choices[i]
			if !slices.Contains(options, step.Chosen) {
				result.Invalid = fmt.Sprintf("action %q unavailable at decision %d", step.Chosen, i+1)
				return result
			}
		}
		result.Steps = append(result.Steps, step)
		if err := actions[step.Chosen].Run(ctx); err != nil {
			result.Invalid = fmt.Sprintf("action %q failed: %v", step.Chosen, err)
			return result
		}
		done[step.Chosen] = true
	}
	if request != nil && len(result.Steps) != len(request.Choices) {
		result.Invalid = "saved order has extra actions"
		return result
	}
	if err := plan.Check(ctx); err != nil {
		result.Failed = true
		result.Failure = err.Error()
	}
	return result
}
