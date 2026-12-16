package scenario

import (
	"slices"
	"testing"
	"time"
)

func TestEventualWindows(t *testing.T) {
	const second = time.Second
	check := EventualCheck{Name: "eventual-delivery", Trigger: "queued", Completion: "delivered",
		EligibleOn: "online", EligibleOff: "offline", Within: 5 * second}
	event := func(at time.Duration, name string) Event {
		return Event{Kind: "milestone", At: at, Occurrence: Occurrence{Name: name}}
	}
	for _, tc := range []struct {
		name   string
		events []Event
		end    time.Duration
		want   []Status
	}{
		{"deadline inclusive", []Event{event(0, "online"), event(0, "queued"), event(5*second, "delivered")}, 5 * second, []Status{Satisfied}},
		{"expires", []Event{event(0, "online"), event(0, "queued"), event(6*second, "delivered")}, 6 * second, []Status{Violation}},
		{"interrupted", []Event{event(0, "online"), event(0, "queued")}, 4 * second, []Status{Inconclusive}},
		{"lost eligibility then new trigger", []Event{event(0, "online"), event(0, "queued"), event(5*second, "offline"), event(5*second, "delivered"), event(6*second, "online"), event(6*second, "queued"), event(7*second, "delivered")}, 7 * second, []Status{Ineligible, Satisfied}},
		{"ineligible trigger", []Event{event(0, "queued"), event(3*second, "online")}, 7 * second, []Status{Unexercised}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := range tc.events {
				tc.events[i].Sequence = uint64(i + 1)
			}
			verdicts := check.Evaluate(Observation{Events: tc.events, At: tc.end, Boundary: uint64(len(tc.events))})
			var statuses []Status
			for _, verdict := range verdicts {
				statuses = append(statuses, verdict.Status)
				if verdict.Status != Unexercised && (verdict.TriggerSequence == 0 || len(verdict.Evidence) == 0) {
					t.Fatalf("missing trigger evidence: %+v", verdict)
				}
			}
			if !slices.Equal(statuses, tc.want) {
				t.Fatalf("got %v, want %v", statuses, tc.want)
			}
		})
	}
}
