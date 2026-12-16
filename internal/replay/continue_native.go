//go:build !sim

package replay

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
)

type historyRunner func(context.Context, Scenario, int64) (Artifact, error)
type continuationPolicy func(*rand.Rand, []string) string

func newPolicyRandom(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
}

func frontierBoundary(a Artifact) (Boundary, error) {
	records := a.Expected.Records
	if !a.Expected.Frontier || len(records) == 0 || records[len(records)-1].Boundary == nil {
		return Boundary{}, errors.New("missing frontier boundary")
	}
	b := *records[len(records)-1].Boundary
	if len(b.Choices) == 0 || !slices.IsSorted(b.Choices) {
		return Boundary{}, errors.New("frontier has no stable enabled choices")
	}
	b.Choices = slices.Clone(b.Choices)
	return b, nil
}

func overlapDecision(choice string) Decision {
	decision := Decision{Action: choice}
	if choice == collect {
		decision.Record = "B"
	}
	return decision
}

func scenarioDecision(input Scenario, choice string) Decision {
	if input.Project != nil {
		return Decision{Action: choice}
	}
	return overlapDecision(choice)
}

// continueHistory runs a known prefix, then chooses at most steps additional
// decisions. The RNG belongs to the host and never changes the simulation seed.
func continueHistory(ctx context.Context, run historyRunner, input Scenario, simulationSeed int64, campaignSeed uint64, steps int, policy continuationPolicy) (Artifact, error) {
	if steps < 0 || steps > maxDecisions || policy == nil {
		return Artifact{}, errors.New("invalid continuation budget or policy")
	}
	random := newPolicyRandom(campaignSeed)
	input.Frontier = true
	input.Decisions = slices.Clone(input.Decisions)
	var previous *Artifact
	var fork int
	for {
		if err := ctx.Err(); err != nil {
			return Artifact{}, err
		}
		outcome, err := run(ctx, input, simulationSeed)
		if err == nil && previous != nil {
			_, err = verifyPrefix(*previous, outcome, fork)
		}
		if err != nil || !outcome.Expected.Frontier || steps == 0 {
			return outcome, err
		}
		boundary, err := frontierBoundary(outcome)
		if err != nil {
			return Artifact{}, err
		}
		choice := policy(random, boundary.Choices)
		if !slices.Contains(boundary.Choices, choice) {
			return Artifact{}, fmt.Errorf("policy chose unavailable action %q at boundary %d", choice, boundary.ID)
		}
		previous, fork = &outcome, boundary.ID
		input.Decisions = append(input.Decisions, scenarioDecision(input, choice))
		steps--
	}
}
