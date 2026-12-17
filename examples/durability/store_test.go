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

// Set to true to repair the acknowledgement protocol.
const syncBeforeAck = false

func put() error {
	f, err := os.Create("key")
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err = f.WriteString("value"); err != nil {
		return err
	}
	if syncBeforeAck {
		if err = f.Sync(); err != nil {
			return err
		}
		dir, err := os.Open(".")
		if err != nil {
			return err
		}
		defer dir.Close()
		return dir.Sync()
	}
	return nil
}

func TestDurability(t *testing.T) {
	if !gosim.IsSim() {
		t.Skip("requires Everett with faults.json")
	}
	// The client survives the outage. Only the simulated disk holds the value.
	ack := make(chan struct{}, 1)
	recovered := make(chan string, 1)
	firstBoot := make(chan struct{}, 1)
	firstBoot <- struct{}{}
	store := func(ctx context.Context) error {
		select {
		case <-firstBoot:
			if err := put(); err != nil {
				return err
			}
			ack <- struct{}{}
		default:
			data, err := os.ReadFile("key")
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			recovered <- string(data)
		}
		<-ctx.Done()
		return nil
	}
	scenario.RunWorkload(t, scenario.Workload{
		Nodes:      []scenario.Node{{Name: "store", Run: store}},
		Properties: []scenario.Property{{ID: "acknowledged-write-survives", Kind: scenario.Always}},
		Run: func(ctx context.Context, w *scenario.WorkloadContext) error {
			timeout := time.After(500 * time.Millisecond)
			select {
			case <-ack:
				w.Event("acknowledged", nil)
			case <-timeout:
				return errors.New("missing acknowledgement")
			}
			select {
			case value := <-recovered:
				w.Always("acknowledged-write-survives", value == "value")
				return nil
			case <-timeout:
				return errors.New("missing recovery read")
			}
		},
	})
}
