//go:build !sim

package scenario

import (
	"context"
	"errors"
)

func (*recoveryRun) currentState() CrashState { return CrashState{} }
func (*workloadRun) enumerateCrashStates(uint64, *CrashReport, func(context.Context, CrashState) error) error {
	return errors.New("CheckCrashStates requires GoSim")
}
