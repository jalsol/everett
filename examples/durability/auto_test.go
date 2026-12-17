package durability

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jalsol/everett/scenario"
	"github.com/neria-cloud/gosim"
)

// Move the acknowledgement after both syncs to fix the protocol.
const acknowledgeEarly = true

func TestAutomaticRecovery(t *testing.T) {
	if !gosim.IsSim() {
		t.Skip("requires Everett --crash-points auto")
	}
	ack := make(chan struct{})
	accepted := make(chan struct{})
	finished := make(chan error, 1)
	acknowledged := false
	write := func() error {
		f, err := os.Create("key")
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err = f.WriteString("value"); err != nil {
			return err
		}
		if acknowledgeEarly {
			close(ack)
			<-accepted
		}
		// A second operation gives Everett a boundary after the acknowledgement.
		if err = os.WriteFile("audit", []byte("sent"), 0600); err != nil {
			return err
		}
		if err = f.Sync(); err != nil {
			return err
		}
		dir, err := os.Open(".")
		if err != nil {
			return err
		}
		defer dir.Close()
		if err = dir.Sync(); err != nil {
			return err
		}
		if !acknowledgeEarly {
			close(ack)
			<-accepted
		}
		return nil
	}
	node := scenario.Node{Name: "store", Run: func(ctx context.Context) error {
		finished <- write()
		<-ctx.Done()
		return nil
	}, Recover: func(ctx context.Context, w *scenario.WorkloadContext, state scenario.CrashState) error {
		data, err := os.ReadFile("key")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		w.Always("acknowledged-write-survives", !acknowledged || string(data) == "value")
		return nil
	}}
	scenario.RunWorkload(t, scenario.Workload{
		Nodes:      []scenario.Node{node},
		Properties: []scenario.Property{{ID: "acknowledged-write-survives", Kind: scenario.Always}},
		Run: func(ctx context.Context, w *scenario.WorkloadContext) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case err := <-finished:
				return err
			case <-ack:
				acknowledged = true
				close(accepted)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case err := <-finished:
				return err
			}
		},
	})
}
