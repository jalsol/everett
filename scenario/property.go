package scenario

import (
	"fmt"
	"slices"
	"time"
)

type Status string

const (
	Satisfied    Status = "satisfied"
	Violation    Status = "violation"
	Unexercised  Status = "unexercised"
	Inconclusive Status = "inconclusive"
)

type Verdict struct {
	Property        string
	Status          Status
	Trigger         string
	TriggerSequence uint64
	Boundary        uint64
	At              time.Duration
	Evidence        []uint64
	Views           []View
	Detail          string
	Affected        []string `json:"affected,omitempty"`
}

func newVerdict(name, trigger string, observation Observation) Verdict {
	return Verdict{Property: name, Trigger: trigger, Status: Unexercised, Boundary: observation.Boundary, At: observation.At}
}

func (v *Verdict) triggered(event Event) {
	v.TriggerSequence = event.Sequence
	v.Evidence = append(v.Evidence, event.Sequence)
}

// milestone looks for actual application events rather than runner commands.
func milestoneEvent(events []Event, name string) (Event, bool) {
	index := slices.IndexFunc(events, func(e Event) bool {
		return e.Kind == "milestone" && e.Occurrence.Name == name
	})
	if index == -1 {
		return Event{}, false
	}
	return events[index], true
}

type SafetyCheck struct {
	Name     string
	Trigger  string
	Evidence EvidenceRequirement
	Check    func([]Snapshot) (bool, string)
}

func (p SafetyCheck) Evaluate(o Observation) Verdict {
	v := newVerdict(p.Name, p.Trigger, o)
	if p.Trigger != "" {
		event, found := milestoneEvent(o.Events, p.Trigger)
		if !found {
			return v
		}
		v.triggered(event)
	}
	snapshots, err := o.Require(p.Evidence)
	if err != nil {
		v.Status, v.Detail = Inconclusive, err.Error()
		return v
	}
	v.Views = slices.Clone(p.Evidence.Views)
	passed, detail := p.Check(snapshots)
	v.Status, v.Detail = Violation, detail
	if passed {
		v.Status = Satisfied
	}
	return v
}

type ReachabilityCheck struct {
	Name      string
	Milestone string
}

func (p ReachabilityCheck) Evaluate(o Observation, complete bool) Verdict {
	v := newVerdict(p.Name, p.Milestone, o)
	if event, found := milestoneEvent(o.Events, p.Milestone); found {
		v.triggered(event)
		v.Status = Satisfied
	} else if complete {
		v.Status, v.Detail = Violation, fmt.Sprintf("campaign ended without milestone %q", p.Milestone)
	} else {
		v.Status, v.Detail = Inconclusive, "campaign ended before reachability was decided"
	}
	return v
}

// HistoricalCheck compares durable commit and peer-acknowledgment evidence
// with a coherent record-membership view after the declared trigger.
type HistoricalCheck struct {
	Name           string
	Trigger        string
	Commit         string
	Acknowledgment string
	Records        View
}

func (p HistoricalCheck) Evaluate(o Observation) Verdict {
	v := newVerdict(p.Name, p.Trigger, o)
	trigger, found := milestoneEvent(o.Events, p.Trigger)
	if !found {
		return v
	}
	v.triggered(trigger)
	snapshots, err := o.Require(EvidenceRequirement{Views: []View{p.Records}})
	if err != nil {
		v.Status, v.Detail = Inconclusive, err.Error()
		return v
	}
	v.Views = []View{p.Records}
	var monitor Obligations
	for _, event := range o.Events {
		if event.Kind != "milestone" {
			continue
		}
		record := event.Fields["record"]
		switch event.Occurrence.Name {
		case p.Commit:
			monitor.Commit(record)
		case p.Acknowledgment:
			monitor.acknowledge(record)
		default:
			continue
		}
		if record == "" {
			v.Status, v.Detail = Inconclusive, "commit or acknowledgment is missing its record ID"
			return v
		}
		v.Evidence = append(v.Evidence, event.Sequence)
	}
	var missing []string
	for _, record := range monitor.Pending() {
		if !slices.Contains(snapshots[0].Records, record) {
			missing = append(missing, record)
		}
	}
	if len(missing) > 0 {
		v.Status, v.Detail, v.Affected = Violation, fmt.Sprintf("missing durable records %v", missing), missing
	} else {
		v.Status, v.Detail = Satisfied, "all pending durable records present"
	}
	return v
}
