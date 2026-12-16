package scenario

import (
	"context"
	"fmt"
	"testing"
)

func runWorkloadPlatform(t *testing.T, ctx context.Context, workload Workload, request string) {
	t.Helper()
	_, err := newWorkloadRun(workload, false, t)
	if err != nil {
		t.Fatal(err)
	}
	t.Fatal(fmt.Sprintf("Everett workload request is not supported yet: %d bytes", len(request)))
}
