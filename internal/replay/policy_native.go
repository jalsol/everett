//go:build !sim

package replay

import "math/rand/v2"

type Policy string

const (
	Uniform Policy = "uniform-v1"
	Guided  Policy = "guided-v1"
)

type policyState struct {
	policy     Policy
	random     *rand.Rand
	selections int
	project    bool
}

func (p *policyState) selectCandidate(eligible []int, pending []Candidate, histories []History, coverage coverageIndex) int {
	if pending[eligible[0]].Parent == 0 {
		return eligible[0]
	}
	p.selections++
	if p.policy == Uniform || p.selections%5 == 0 {
		return eligible[p.random.IntN(len(eligible))]
	}
	visits := func(c Candidate) int {
		source := histories[c.Parent-1].Projection
		return coverage.Uploads.visits(source.Uploads, c.Action) +
			coverage.Lifecycle.visits(source.Lifecycle, c.Action) +
			coverage.Concurrency.visits(source.Concurrency, c.Action)
	}
	newTrigger := func(c Candidate) bool {
		return !p.project && c.Action == finishSync && coverage.Triggers[preservationCheck] == 0
	}
	best := eligible[0]
	for _, index := range eligible[1:] {
		c, incumbent := pending[index], pending[best]
		switch cv, iv := visits(c), visits(incumbent); {
		case cv != iv:
			if cv < iv {
				best = index
			}
		case newTrigger(c) != newTrigger(incumbent):
			if newTrigger(c) {
				best = index
			}
		case c.Depth < incumbent.Depth || (c.Depth == incumbent.Depth && c.ID < incumbent.ID):
			best = index
		}
	}
	return best
}

func (g projectionGraph) visits(from, action string) int {
	total := 0
	for edge, visits := range g.Edges {
		if edge.From == from && edge.Action == action {
			total += visits
		}
	}
	return total
}
