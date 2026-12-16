//go:build sim

package replay

import (
	"log/slog"
	"os"
	"testing"

	"github.com/neria-cloud/gosim/rt"
)

func TestWorker(t *testing.T) {
	if rt.Info().Toolchain != "go1.26.12" {
		t.Fatalf("unexpected simulation identity: %+v", rt.Info())
	}
}

func TestCollectorWorker(t *testing.T) {
	order := os.Getenv(collectorOrderEnv)
	if order != commitFirst && order != ackFirst {
		t.Fatalf("invalid collector completion order %q", order)
	}
	initial, final, preserved := runCollector(order)
	slog.Info("everett.collector", "initial", initial, "final", final, preservationCheck, preserved)
}
