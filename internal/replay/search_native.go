//go:build !sim

package replay

import (
	"context"
	"fmt"
	"slices"
	"time"
)

type SearchOptions struct {
	Input          Scenario
	SimulationSeed int64
	CampaignSeed   uint64
	Policy         Policy
	Runs           int
	Depth          int
	WallTime       time.Duration
}

type History struct {
	ID         string
	Parent     string
	Prefix     string
	Artifact   Artifact
	Rejection  string
	Projection Projection
}

type Candidate struct {
	ID       string
	Parent   int
	Action   string
	Boundary int
	Depth    int
}

type Campaign struct {
	Histories      []History
	Remaining      []Candidate
	Runs           int
	Exhaustive     bool
	Stop           string
	Elapsed        time.Duration
	Coverage       Coverage
	Policy         Policy
	CampaignSeed   uint64
	SimulationSeed int64
}

func explore(ctx context.Context, run historyRunner, options SearchOptions) (result Campaign, err error) {
	if options.Runs < 1 || options.Depth < 0 || options.WallTime <= 0 ||
		(options.Input.Overlap == nil && options.Input.Project == nil) {
		return Campaign{}, fmt.Errorf("search needs a scenario and valid run, depth, and wall-time limits")
	}
	if options.Policy != Uniform && options.Policy != Guided {
		return Campaign{}, fmt.Errorf("unknown policy %q", options.Policy)
	}
	policy := policyState{policy: options.Policy, random: newPolicyRandom(options.CampaignSeed), project: options.Input.Project != nil}
	required := []string{scenarioProperty(options.Input)}
	started := time.Now()
	defer func() { result.Elapsed = time.Since(started) }()
	ctx, cancel := context.WithTimeout(ctx, options.WallTime)
	defer cancel()
	result = Campaign{Remaining: []Candidate{{ID: "root"}}, Policy: options.Policy,
		CampaignSeed: options.CampaignSeed, SimulationSeed: options.SimulationSeed}
	rejected := false
	var indexCoverage coverageIndex
	defer func() { result.Coverage = indexCoverage.totals() }()
	for len(result.Remaining) != 0 {
		switch {
		case ctx.Err() != nil:
			result.Stop = "wall-time-limit"
		case result.Runs == options.Runs:
			result.Stop = "run-limit"
		}
		var eligible []int
		for index, candidate := range result.Remaining {
			if candidate.Depth <= options.Depth {
				eligible = append(eligible, index)
			}
		}
		if result.Stop == "" && len(eligible) == 0 {
			result.Stop = "depth-limit"
		}
		if result.Stop != "" {
			break
		}
		index := policy.selectCandidate(eligible, result.Remaining, result.Histories, indexCoverage)
		next := result.Remaining[index]
		history := History{ID: next.ID}
		input := options.Input
		input.Frontier = true
		if next.Parent != 0 {
			parent := result.Histories[next.Parent-1]
			history.Parent = parent.ID
			input.Decisions = append(slices.Clone(parent.Artifact.Scenario.Decisions), scenarioDecision(input, next.Action))
		}
		actual, err := run(ctx, input, options.SimulationSeed)
		result.Runs++
		if ctx.Err() != nil {
			result.Stop = "wall-time-limit"
			break
		}
		result.Remaining = slices.Delete(result.Remaining, index, index+1)
		history.Artifact = actual
		switch {
		case err != nil:
			history.Rejection = err.Error()
		case actual.Expected.Invalid != "":
			history.Rejection = actual.Expected.Invalid
		case next.Parent != 0:
			parent := result.Histories[next.Parent-1]
			prefix, err := verifyPrefix(parent.Artifact, actual, next.Boundary)
			if err != nil {
				history.Rejection = err.Error()
			}
			history.Prefix = prefix
		}
		if history.Rejection == "" && !actual.Expected.Frontier {
			if code, reason := verdictResult(actual.Expected.Verdicts, required); code == 2 {
				history.Rejection = reason
			}
		}
		if history.Rejection == "" {
			history.Projection = project(actual)
			var source Projection
			if next.Parent != 0 {
				source = result.Histories[next.Parent-1].Projection
			}
			indexCoverage.record(source, next.Action, history.Projection, actual.Expected.Verdicts)
		}
		result.Histories = append(result.Histories, history)
		if history.Rejection != "" {
			rejected = true
			continue
		}
		if actual.Expected.Frontier {
			boundary, err := frontierBoundary(actual)
			if err != nil {
				return result, err
			}
			for _, choice := range boundary.Choices {
				result.Remaining = append(result.Remaining, Candidate{ID: history.ID + "/" + choice,
					Parent: len(result.Histories), Action: choice, Boundary: boundary.ID, Depth: next.Depth + 1})
			}
		}
	}
	switch {
	case result.Stop != "":
	case rejected:
		result.Stop = "rejected-histories"
	default:
		result.Stop, result.Exhaustive = "frontier-exhausted", true
	}
	return result, nil
}
