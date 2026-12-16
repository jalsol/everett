// Command demo runs the four collector scenarios with the Everett SDK.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/jalsol/everett/examples/collector"
)

func main() {
	ctx := context.Background()
	fmt.Println("Fixture | Decisions | Final queue | Preservation")
	for _, fixture := range []struct {
		name   string
		faulty bool
	}{{"clean", false}, {"faulty", true}} {
		for _, order := range [][2]string{
			{collector.FinishSync, collector.CollectB},
			{collector.CollectB, collector.FinishSync},
		} {
			if err := demonstrate(ctx, fixture.name, fixture.faulty, order); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
	}
}

func demonstrate(ctx context.Context, name string, faulty bool, order [2]string) (err error) {
	trial, err := collector.Begin(ctx, faulty, true)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, trial.Close(ctx)) }()
	for _, action := range order {
		if err := trial.Choose(ctx, action); err != nil {
			return err
		}
	}
	state := trial.Observe()
	verdict := collector.CheckPreservation(state)
	fmt.Printf("%s | %s, %s | %v | %s\n", name, order[0], order[1], state.Snapshots[0].Records, verdict.Status)
	return nil
}
