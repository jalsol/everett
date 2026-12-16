//go:build sim

package replay

import (
	"testing"

	"github.com/neria-cloud/gosim/rt"
)

func TestWorker(t *testing.T) {
	if rt.Info().Toolchain != "go1.26.12" {
		t.Fatalf("unexpected simulation identity: %+v", rt.Info())
	}
}
