package scenario

import (
	"context"
	"strings"
	"testing"
)

func TestInvalidCrashCheckpoint(t *testing.T) {
	callback := func(context.Context, CrashState) error { return nil }
	for _, tc := range []struct {
		name             string
		fs, busy, faults bool
		max              uint64
		check            func(context.Context, CrashState) error
		want             string
	}{
		{"disabled", false, false, false, 1, callback, "fs enabled"},
		{"nested", true, true, false, 1, callback, "overlapping"},
		{"scheduled", true, false, true, 1, callback, "scheduled faults"},
		{"zero", true, false, false, 0, callback, "MaxStates"},
		{"nil", true, false, false, 1, nil, "callback"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &workloadRun{recovery: recoveryRun{fs: tc.fs, busy: tc.busy}}
			if tc.faults {
				r.faults = &faultController{}
			}
			w := WorkloadContext{run: r}
			_, err := w.CheckCrashStates("store", CrashOptions{MaxStates: tc.max}, tc.check)
			if err == nil || !strings.Contains(err.Error(), tc.want) || r.invalidErr() == nil || len(r.recovery.checks) != 0 {
				t.Fatalf("err=%v invalid=%v", err, r.invalidErr())
			}
		})
	}
}
