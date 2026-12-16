//go:build !sim

package scenario

import "github.com/jalsol/everett/internal/testprotocol"

type noopFaultApplier struct{}

func (noopFaultApplier) apply(testprotocol.FaultClass, string) (func() error, string, error) {
	return nil, "", nil
}

func newFaultApplier(*workloadNodes, []string) faultApplier { return noopFaultApplier{} }
