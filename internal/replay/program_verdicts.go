//go:build !sim

package replay

import (
	"fmt"

	"github.com/jalsol/everett/internal/testprotocol"
	"github.com/jalsol/everett/scenario"
)

type propertyCounts struct {
	trueCount  int
	falseCount int
}

func aggregateProgramVerdicts(catalog []testprotocol.Property, histories []ProgramHistory, complete bool) []Verdict {
	counts := make(map[string]*propertyCounts, len(catalog))
	for _, property := range catalog {
		counts[property.ID] = &propertyCounts{}
	}
	for _, history := range histories {
		if history.Error != "" {
			continue
		}
		for _, evaluation := range history.Evaluations {
			counter := counts[evaluation.Property]
			if counter == nil {
				continue
			}
			if evaluation.Condition {
				counter.trueCount++
			} else {
				counter.falseCount++
			}
		}
	}
	verdicts := make([]Verdict, 0, len(catalog))
	for _, property := range catalog {
		counter := counts[property.ID]
		total := counter.trueCount + counter.falseCount
		status, detail := scenario.Unexercised, ""
		switch scenario.PropertyKind(property.Kind) {
		case scenario.Always, scenario.AlwaysOrUnreachable:
			switch {
			case counter.falseCount > 0:
				status = scenario.Violation
				detail = fmt.Sprintf("assertion failed in %d of %d evaluations", counter.falseCount, total)
			case counter.trueCount > 0:
				status = scenario.Satisfied
			case !complete:
				detail = "campaign ended before the property was evaluated"
			default:
				detail = "property was never evaluated"
			}
		case scenario.Sometimes, scenario.Reachable:
			switch {
			case counter.trueCount > 0:
				status = scenario.Satisfied
			case total == 0 && !complete:
				detail = "campaign ended before the property was decided"
			case total == 0:
				detail = "property was never evaluated"
			default:
				detail = fmt.Sprintf("condition held in 0 of %d evaluations", total)
			}
		case scenario.Unreachable:
			switch {
			case counter.trueCount > 0:
				status = scenario.Violation
				detail = fmt.Sprintf("site was reached %d times", counter.trueCount)
			case counter.falseCount > 0:
				status = scenario.Satisfied
			case !complete:
				detail = "campaign ended before the property was decided"
			default:
				detail = "site was not reached"
			}
		}
		verdicts = append(verdicts, Verdict{
			Name: property.ID, Exercised: total > 0, Passed: status == scenario.Satisfied,
			Property: &scenario.Verdict{Property: property.ID, Status: status, Detail: detail},
		})
	}
	return verdicts
}

type programCatalog struct {
	properties []testprotocol.Property
}

func sameProgramCatalog(left, right []testprotocol.Property) bool {
	if len(left) != len(right) {
		return false
	}
	kinds := make(map[string]string, len(left))
	for _, property := range left {
		kinds[property.ID] = property.Kind
	}
	for _, property := range right {
		if kind, exists := kinds[property.ID]; !exists || kind != property.Kind {
			return false
		}
	}
	return true
}

func (c *programCatalog) merge(properties []testprotocol.Property) error {
	if len(c.properties) == 0 {
		c.properties = append([]testprotocol.Property(nil), properties...)
		return nil
	}
	if !sameProgramCatalog(c.properties, properties) {
		return fmt.Errorf("property catalog changed between campaign runs")
	}
	return nil
}
