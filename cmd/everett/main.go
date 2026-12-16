// everett fuzzes an ordinary program and reports findings.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/jalsol/everett/internal/replay"
	"github.com/jalsol/everett/internal/testprotocol"
)

func main() {
	summary, format := dispatch(os.Args[1:])
	var err error
	if format == "json" {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(summary)
	} else {
		_, err = io.WriteString(os.Stdout, renderExploration(summary, os.Args[0], format == "trace"))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(summary.ExitCode)
}

func dispatch(args []string) (replay.Summary, string) {
	format := "json"
	if len(args) == 0 {
		return replay.NewSummary("", 2, "usage: everett fuzz|inspect|replay"), format
	}
	command := args[0]
	request := replay.Request{Command: command}
	invalid := func(err error) (replay.Summary, string) {
		return replay.NewSummary(command, 2, err.Error()), format
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	switch command {
	case "fuzz":
		var program replay.ProgramRequest
		test := flags.String("test", "", "top-level Go test that calls scenario.RunWorkload")
		pkg := flags.String("package", "", "Go package containing --test (default current package)")
		seedSpec := flags.String("seeds", "1", "simulation seeds or ranges, for example 1-5,9")
		flags.Func("format", "output format: json, text, or trace", func(value string) error {
			switch value {
			case "json", "text", "trace":
				format = value
				return nil
			default:
				return fmt.Errorf("unknown output format %q (use json, text, or trace)", value)
			}
		})
		policy := flags.String("policy", "guided", "uniform or guided parent selection")
		flags.StringVar(&program.Output, "output", ".gosim/findings", "directory for retained evidence")
		flags.IntVar(&program.Runs, "runs", 5, "maximum worker runs")
		flags.DurationVar(&program.WallTime, "wall", 5*time.Second, "maximum campaign time")
		flags.Uint64Var(&program.CampaignSeed, "campaign-seed", 1, "host policy and fresh input seed")
		flags.Uint64Var(&program.InputSeed, "input-seed", 0, "base input decision seed (default campaign seed)")
		faultProfilePath := flags.String("fault-profile", "", "JSON fault profile file")
		if err := flags.Parse(args[1:]); err != nil {
			return invalid(err)
		}
		if flags.NArg() != 0 || *test == "" || program.Runs <= 0 || program.WallTime <= 0 {
			return invalid(errors.New("fuzz requires --test and positive --runs and --wall limits"))
		}
		seeds, err := replay.ParseSimulationSeeds(*seedSpec)
		if err != nil {
			return invalid(err)
		}
		program.Seeds = seeds
		program.Project = replay.ProjectTest{Package: *pkg, Name: *test}
		program.Policy = replay.Policy(*policy + "-v1")
		if program.Policy != replay.Uniform && program.Policy != replay.Guided {
			return invalid(fmt.Errorf("unknown policy %q", *policy))
		}
		output, err := filepath.Abs(program.Output)
		if err != nil {
			return invalid(err)
		}
		program.Output = output
		if *faultProfilePath != "" {
			data, err := os.ReadFile(*faultProfilePath)
			if err != nil {
				return invalid(err)
			}
			profile, err := testprotocol.DecodeFaultProfile(data)
			if err != nil {
				return invalid(err)
			}
			program.FaultProfile = &profile
		}
		request.Program = &program
	case "inspect":
		if len(args) != 2 {
			return invalid(errors.New("usage: everett inspect ARTIFACT"))
		}
		return replay.Inspect(args[1]), format
	case "replay":
		flags.StringVar(&request.Mode, "mode", "", "exact or regression")
		if err := flags.Parse(args[1:]); err != nil {
			return invalid(err)
		}
		if flags.NArg() != 1 || (request.Mode != "exact" && request.Mode != "regression") {
			return invalid(errors.New("usage: everett replay --mode exact|regression ARTIFACT"))
		}
		path, err := filepath.Abs(flags.Arg(0))
		if err != nil {
			return invalid(err)
		}
		request.Artifact = path
	default:
		return invalid(fmt.Errorf("unknown command %q", command))
	}
	summary, err := invoke(request)
	if err != nil {
		return invalid(err)
	}
	return summary, format
}

func invoke(request replay.Request) (replay.Summary, error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch request.Command {
	case "fuzz":
		return replay.RunProgram(ctx, request)
	case "replay":
		inspection := replay.Inspect(request.Artifact)
		if inspection.Artifact == nil {
			return replay.Summary{}, errors.New(inspection.Error)
		}
		return replay.ReplayProgram(ctx, request)
	default:
		return replay.Summary{}, fmt.Errorf("unknown command %q", request.Command)
	}
}
