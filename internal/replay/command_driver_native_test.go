//go:build !sim

package replay

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

func TestEverettDriver(t *testing.T) {
	input := os.Getenv("EVERETT_DRIVER_REQUEST")
	if input == "" {
		t.Skip("invoked by the everett command")
	}
	data, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	var request Request
	if err := decodeJSON(data, &request); err != nil {
		t.Fatal(err)
	}
	driver := new(adapter)
	driver.warm(t)
	run := func(ctx context.Context, s Scenario, seed int64) (Artifact, error) {
		return driver.runContext(ctx, t, s, seed)
	}
	output, err := json.Marshal(executeRequest(t.Context(), request, run))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("EVERETT_DRIVER_RESPONSE"), output, 0o600); err != nil {
		t.Fatal(err)
	}
}
