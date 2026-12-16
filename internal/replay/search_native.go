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
	Runs           int
	Depth          int
	WallTime       time.Duration
}

type History struct {
	ID         string
	Parent     string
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
	Histories  []History
	Remaining  []Candidate
	Runs       int
	Exhaustive bool
	Stop       string
	Elapsed    time.Duration
	Coverage   Coverage
}

func explore(ctx context.Context, run historyRunner, options SearchOptions) (result Campaign, err error) {
	if options.Runs < 1 || options.Depth < 0 || options.WallTime <= 0 || options.Input.Overlap == nil {
		return Campaign{}, fmt.Errorf("search needs an overlap fixture and valid run, depth, and wall-time limits")
	}
	started := time.Now()
	defer func() { result.Elapsed = time.Since(started) }()
	ctx, cancel := context.WithTimeout(ctx, options.WallTime)
	defer cancel()
	result = Campaign{Remaining: []Candidate{{ID: "root"}}}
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
		index := slices.IndexFunc(result.Remaining, func(c Candidate) bool { return c.Depth <= options.Depth })
		if result.Stop == "" && index < 0 {
			result.Stop = "depth-limit"
		}
		if result.Stop != "" {
			break
		}
		next := result.Remaining[index]
		history := History{ID: next.ID}
		input := options.Input
		input.Frontier = true
		if next.Parent != 0 {
			parent := result.Histories[next.Parent-1]
			history.Parent = parent.ID
			input.Decisions = append(slices.Clone(parent.Artifact.Scenario.Decisions), overlapDecision(next.Action))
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
			if _, err := verifyPrefix(parent.Artifact, actual, next.Boundary); err != nil {
				history.Rejection = err.Error()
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
