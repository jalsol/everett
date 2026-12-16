package scenario

import (
	"fmt"
	"slices"
	"testing"
)

func TestDeclaredProperties(t *testing.T) {
	queue := View{"queue", "records"}
	observed := Observation{
		Boundary: 4,
		Events: []Event{
			{Kind: "milestone", Sequence: 1, Occurrence: Occurrence{Operation: ID{Epoch: 1}, Name: "committed"}, Fields: map[string]string{"record": "B"}},
			{Kind: "restart", Sequence: 2, Occurrence: Occurrence{Operation: ID{Epoch: 2}}},
		},
		Snapshots: []Snapshot{{Component: "queue", View: "records", Revision: 2, Values: map[string]int64{"depth": 5}}},
	}
	safety := SafetyCheck{Name: "bounded-queue", Evidence: EvidenceRequirement{Views: []View{queue}}, Check: func(s []Snapshot) (bool, string) {
		const limit = 3
		depth := s[0].Values["depth"]
		return depth <= limit, fmt.Sprintf("queue depth %d, limit %d", depth, limit)
	}}
	if verdict := safety.Evaluate(observed); verdict.Status != Violation || verdict.Detail != "queue depth 5, limit 3" {
		t.Fatalf("queue verdict: %+v", verdict)
	}
	recovery := ReachabilityCheck{Name: "recovery-required", Milestone: "recovered"}
	if verdict := recovery.Evaluate(observed, true); verdict.Status != Violation {
		t.Fatalf("reachability: %+v", verdict)
	}
	preservation := HistoricalCheck{Name: "preserve-records", Trigger: "recovered", Commit: "committed", Acknowledgment: "acked", Records: queue}
	if verdict := preservation.Evaluate(observed); verdict.Status != Unexercised {
		t.Fatalf("missing recovery exercised preservation: %+v", verdict)
	}
	observed.Events = append(observed.Events, Event{Kind: "milestone", Sequence: 3, Occurrence: Occurrence{Operation: ID{Epoch: 2}, Name: "recovered"}})
	if verdict := preservation.Evaluate(observed); verdict.Status != Violation ||
		verdict.Detail != "missing durable records [B]" || !slices.Equal(verdict.Evidence, []uint64{3, 1}) || verdict.Boundary != 4 {
		t.Fatalf("cross-epoch evidence: %+v", verdict)
	}
}
