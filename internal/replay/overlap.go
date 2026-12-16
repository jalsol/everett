package replay

import (
	"fmt"
	"slices"

	overlap "github.com/jalsol/everett/examples/collector"
)

type OverlapConfig struct {
	Faulty bool `json:"faulty"`
	Holds  bool `json:"holds"`
}

const (
	collectB   = overlap.CollectB
	finishSync = overlap.FinishSync
)

func overlapScenario(faulty, holds bool, first string) Scenario {
	choices := []Decision{{Action: collectB, Record: "B"}, {Action: finishSync}}
	if first == finishSync {
		choices[0], choices[1] = choices[1], choices[0]
	}
	return Scenario{Version: artifactVersion, Overlap: &OverlapConfig{Faulty: faulty, Holds: holds}, Decisions: choices}
}

func (s Scenario) validateOverlap() error {
	if len(s.Decisions) > maxDecisions || (!s.Frontier && len(s.Decisions) != 2) {
		return fmt.Errorf("overlap requires two decisions")
	}
	enabled := []string{collectB, finishSync}
	for i, decision := range s.Decisions {
		index := slices.Index(enabled, decision.Action)
		if index < 0 && !s.Frontier {
			return fmt.Errorf("decisions[%d].action: %q unavailable", i, decision.Action)
		}
		if (decision.Action == collectB && decision.Record != "B") ||
			(decision.Action == finishSync && decision.Record != "") {
			return fmt.Errorf("decisions[%d].record: invalid for %s", i, decision.Action)
		}
		if index >= 0 {
			enabled = slices.Delete(enabled, index, index+1)
		}
	}
	return nil
}
