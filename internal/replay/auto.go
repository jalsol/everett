//go:build !sim

package replay

import (
	"fmt"
	"slices"

	"github.com/jalsol/everett/internal/testprotocol"
)

func autoPlan(a *testprotocol.AutoTrace) *testprotocol.AutoPlan {
	if a == nil {
		return nil
	}
	p := a.Plan
	return &p
}

// Source lines can move in a fixed build. Require the same ordered node and
// operation sequence through the selected occurrence.
func sameAutoTarget(before, after *testprotocol.AutoTrace) bool {
	if before == nil || after == nil {
		return before == after
	}
	return before.Plan == after.Plan && slices.EqualFunc(before.Points, after.Points, func(a, b testprotocol.Mutation) bool { return a.Node == b.Node && a.Operation == b.Operation })
}

type crashSearch struct {
	discovery *ProgramRun
	next      int
	schedules int
}

func (s *crashSearch) prepare(req *testprotocol.WorkloadRequest, opts ProgramRequest) {
	plan := *opts.Auto
	req.Auto = &plan
	if s.discovery == nil {
		req.Seed = int64(opts.CampaignSeed) + int64(s.schedules)
		if len(opts.Seeds) > 0 {
			req.Seed = opts.Seeds[s.schedules%len(opts.Seeds)]
		}
		s.schedules++
		return
	}
	plan.Target = s.next
	req.Seed = s.discovery.Seed
	req.InputSeed = s.discovery.InputSeed
	req.Decisions = slices.Clone(s.discovery.Decisions)
}

func (s *crashSearch) accept(p *ProgramRun) error {
	if p.Auto == nil {
		return fmt.Errorf("automatic crash trace missing")
	}
	if s.discovery == nil {
		if len(p.Auto.Points) == 0 {
			return fmt.Errorf("no crash points discovered")
		}
		s.discovery = p
		s.next = 1
		return nil
	}
	if !slices.Equal(s.discovery.Auto.Points[:s.next], p.Auto.Points) {
		return fmt.Errorf("mutation sequence diverged at crash point %d", s.next)
	}
	s.next++
	if s.next > len(s.discovery.Auto.Points) {
		s.discovery = nil
		s.next = 0
	}
	return nil
}
