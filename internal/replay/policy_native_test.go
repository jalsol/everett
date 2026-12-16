//go:build !sim

package replay

import "testing"

func TestSeededSelection(t *testing.T) {
	branches := []Candidate{
		{ID: "z", Parent: 1, Action: "frequent", Depth: 1},
		{ID: "b", Parent: 1, Action: "b", Depth: 1},
		{ID: "a", Parent: 1, Action: "a", Depth: 1},
		{ID: "trigger", Parent: 1, Action: finishSync, Depth: 2},
	}
	projection := Projection{"1", "active", "held"}
	histories := []History{{Projection: projection}}
	var index coverageIndex
	index.record(projection, "frequent", projection, nil)
	eligible := []int{0, 1, 2, 3}
	guided := policyState{policy: Guided, random: newPolicyRandom(1)}
	if got := guided.selectCandidate(eligible, branches, histories, index); got != 3 {
		t.Fatalf("new trigger should win tie: %d", got)
	}
	index.Triggers = map[string]int{preservationCheck: 1}
	for i := 0; i < 3; i++ {
		if got := guided.selectCandidate(eligible, branches, histories, index); got != 2 {
			t.Fatalf("least visits, depth, lexical order: %d", got)
		}
	}
	// Use a seed whose uniform draw selects the low-priority visited branch.
	var seed uint64
	for newPolicyRandom(seed).IntN(len(eligible)) != 0 {
		seed++
	}
	guided.random = newPolicyRandom(seed)
	uniform := policyState{policy: Uniform, random: newPolicyRandom(seed)}
	first := guided.selectCandidate(eligible, branches, histories, index)
	second := uniform.selectCandidate(eligible, branches, histories, index)
	if first != 0 || first != second {
		t.Fatalf("fifth pick and uniform draw should reach the visited branch: %d / %d", first, second)
	}
}
