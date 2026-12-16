//go:build !sim

package replay

import (
	"context"
	"fmt"
	"slices"
)

type SearchOptions struct {
	Input          Scenario
	SimulationSeed int64
	CampaignSeed   uint64
	Runs           int
}

type History struct {
	ID        string
	Parent    string
	Artifact  Artifact
	Rejection string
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
}

func explore(ctx context.Context, run historyRunner, options SearchOptions) (Campaign, error) {
	if options.Runs < 1 || options.Input.Overlap == nil {
		return Campaign{}, fmt.Errorf("search needs an overlap fixture and a positive run budget")
	}
	result := Campaign{Remaining: []Candidate{{ID: "root"}}}
	rejected := false
	for len(result.Remaining) != 0 && result.Runs < options.Runs {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		next := result.Remaining[0]
		result.Remaining = result.Remaining[1:]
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
	case len(result.Remaining) != 0:
		result.Stop = "run-limit"
	case rejected:
		result.Stop = "rejected-histories"
	default:
		result.Stop, result.Exhaustive = "frontier-exhausted", true
	}
	return result, nil
}
