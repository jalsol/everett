package scenario

import (
	"fmt"
	"time"
)

const Ineligible Status = "ineligible"

// EventualCheck opens a window on Trigger while eligible. An empty EligibleOn
// means the check starts eligible. EligibleOff closes an open window.
type EventualCheck struct {
	Name, Trigger, Completion string
	EligibleOn, EligibleOff   string
	Within                    time.Duration
}

// Evaluate processes all events at a deadline in journal order before
// expiring its window. Observation time is the last observable campaign time.
func (p EventualCheck) Evaluate(o Observation) []Verdict {
	if p.Within <= 0 || p.Trigger == "" || p.Completion == "" {
		v := newVerdict(p.Name, p.Trigger, o)
		v.Status, v.Detail = Inconclusive, "eventual check requires a trigger, completion, and positive deadline"
		return []Verdict{v}
	}
	eligible := p.EligibleOn == ""
	var verdicts []Verdict
	var open *Verdict
	var deadline time.Duration
	var boundary uint64
	finish := func(status Status, at time.Duration, sequence uint64, detail string) {
		open.Status, open.At, open.Boundary, open.Detail = status, at, sequence, detail
		verdicts = append(verdicts, *open)
		open = nil
	}
	expire := func() {
		finish(Violation, deadline, boundary, fmt.Sprintf("completion absent after %s of eligible virtual time", p.Within))
	}
	for _, event := range o.Events {
		if open != nil && event.At > deadline {
			expire()
		}
		boundary = event.Sequence
		if event.Kind != "milestone" {
			continue
		}
		name := event.Occurrence.Name
		switch {
		case name == p.EligibleOn:
			eligible = true
		case name == p.EligibleOff:
			eligible = false
			if open != nil {
				open.Evidence = append(open.Evidence, event.Sequence)
				finish(Ineligible, event.At, boundary, "eligibility ended before completion")
			}
		}
		if open != nil && name == p.Completion {
			open.Evidence = append(open.Evidence, event.Sequence)
			finish(Satisfied, event.At, boundary, "completion observed within the window")
		}
		if open == nil && eligible && name == p.Trigger {
			v := newVerdict(p.Name, p.Trigger, o)
			v.triggered(event)
			open = &v
			deadline = event.At + p.Within
		}
	}
	if open != nil {
		if o.At >= deadline {
			expire()
		} else {
			finish(Inconclusive, o.At, o.Boundary, "observation ended before the deadline")
		}
	}
	if len(verdicts) == 0 {
		verdicts = append(verdicts, newVerdict(p.Name, p.Trigger, o))
	}
	return verdicts
}
