package durability

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jalsol/everett/scenario"
	"github.com/neria-cloud/gosim"
)

func TestCrashStates(t *testing.T) {
	checkStore(t, 64, nil)
}

func checkStore(t *testing.T, limit uint64, inspect func() error) {
	if !gosim.IsSim() {
		t.Skip("requires Everett with fs")
	}
	ack := make(chan error, 1)
	store := func(ctx context.Context) error {
		ack <- put()
		<-ctx.Done()
		return nil
	}
	scenario.RunWorkload(t, scenario.Workload{
		Nodes:      []scenario.Node{{Name: "store", Run: store}},
		Properties: []scenario.Property{{ID: "acknowledged-write-survives", Kind: scenario.Always}},
		Run: func(ctx context.Context, w *scenario.WorkloadContext) error {
			select {
			case err := <-ack:
				if err != nil {
					return err
				}
			case <-time.After(500 * time.Millisecond):
				return errors.New("no acknowledgement")
			}
			w.Event("acknowledged", nil)
			_, err := w.CheckCrashStates("store", scenario.CrashOptions{MaxStates: limit}, func(ctx context.Context, state scenario.CrashState) error {
				data, err := os.ReadFile("key")
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				w.Always("acknowledged-write-survives", string(data) == "value")
				if inspect != nil {
					return inspect()
				}
				return nil
			})
			return err
		},
	})
}
