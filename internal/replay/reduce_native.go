//go:build !sim

package replay

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

type ReductionStep struct {
	ID       string   `json:"id"`
	Decision Decision `json:"decision"`
	Requires []string `json:"requires,omitempty"`
}

type ReductionAttempt struct {
	Removed []string `json:"removed"`
	Result  string   `json:"result"`
}

type Reduction struct {
	Original Finding            `json:"original"`
	Shortest Finding            `json:"shortest"`
	Steps    []ReductionStep    `json:"steps"`
	Attempts []ReductionAttempt `json:"attempts,omitempty"`
	Stop     string             `json:"stop"`
}

func decisionSteps(s Scenario) []ReductionStep {
	steps := make([]ReductionStep, len(s.Decisions))
	for i, decision := range s.Decisions {
		steps[i] = ReductionStep{ID: fmt.Sprintf("%d/%s", i+1, decision.Action), Decision: decision}
	}
	return steps
}

func removeSteps(steps []ReductionStep, from, to int) ([]ReductionStep, []string) {
	removed := make(map[string]bool)
	for _, step := range steps[from:to] {
		removed[step.ID] = true
	}
	var retained []ReductionStep
	var ids []string
	// Prerequisites precede their dependents, so one pass closes the removal.
	for _, step := range steps {
		if removed[step.ID] || slices.ContainsFunc(step.Requires, func(id string) bool { return removed[id] }) {
			removed[step.ID] = true
			ids = append(ids, step.ID)
		} else {
			retained = append(retained, step)
		}
	}
	return retained, ids
}

func reduceFinding(ctx context.Context, run historyRunner, original Finding, steps []ReductionStep, attempts int) (Reduction, error) {
	result := Reduction{Original: original, Shortest: original, Steps: slices.Clone(steps)}
	if !original.Confirmed || attempts < 0 || len(steps) != len(original.Discovery.Scenario.Decisions) {
		return result, fmt.Errorf("reduction requires a confirmed finding, its decisions, and a nonnegative attempt limit")
	}
	known := make(map[string]bool)
	for i, step := range steps {
		if step.ID == "" || known[step.ID] || step.Decision != original.Discovery.Scenario.Decisions[i] ||
			slices.ContainsFunc(step.Requires, func(id string) bool { return !known[id] }) {
			return result, fmt.Errorf("invalid reduction step %d", i+1)
		}
		known[step.ID] = true
	}
	tried := make(map[string]bool)
	for width := max(1, len(steps)/2); width > 0; width /= 2 {
		for i := 0; i < len(result.Steps); {
			if ctx.Err() != nil {
				result.Stop = "time-limit"
				return result, nil
			}
			candidate, removed := removeSteps(result.Steps, i, min(len(result.Steps), i+width))
			i += width
			ids := make([]string, len(candidate))
			for j, step := range candidate {
				ids[j] = step.ID
			}
			key, _ := json.Marshal(ids)
			if tried[string(key)] {
				continue
			}
			if len(result.Attempts) == attempts {
				result.Stop = "attempt-limit"
				return result, nil
			}
			tried[string(key)] = true
			trial := ReductionAttempt{Removed: removed}
			input := original.Discovery.Scenario
			input.Decisions = make([]Decision, len(candidate))
			for j, step := range candidate {
				input.Decisions[j] = step.Decision
			}
			observed, err := run(ctx, input, original.Discovery.Identity.Seed)
			switch {
			case err != nil:
				trial.Result = err.Error()
			case observed.Expected.Frontier || observed.Expected.Invalid != "":
				trial.Result = "unfinished or invalid candidate"
			case !hasViolation(observed, original.Signature):
				trial.Result = "required violation absent or changed"
			default:
				checked := confirmFinding(ctx, run, observed, original.Signature)
				trial.Result = checked.Diagnostic
				if checked.Confirmed {
					trial.Result = "verified"
					result.Shortest, result.Steps = checked, candidate
					i = 0
				}
			}
			result.Attempts = append(result.Attempts, trial)
		}
	}
	result.Stop = "candidates-exhausted"
	return result, nil
}
