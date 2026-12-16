// everett launches the native replay driver and reports its result.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/jalsol/everett/internal/replay"
	"github.com/jalsol/everett/internal/testprotocol"
)

const collectorScenario = "collector"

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
		return replay.NewSummary("", 2, "usage: everett explore|fuzz|inspect|replay"), format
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
		policy := flags.String("policy", "guided", "uniform or guided")
		flags.StringVar(&program.Output, "output", ".gosim/findings", "directory for retained evidence")
		flags.IntVar(&program.Runs, "runs", 5, "maximum worker runs")
		flags.DurationVar(&program.WallTime, "wall", 5*time.Second, "maximum campaign time")
		flags.Uint64Var(&program.CampaignSeed, "campaign-seed", 1, "host policy and input seed")
		flags.Uint64Var(&program.InputSeed, "input-seed", 0, "input decision seed (default campaign seed)")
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
	case "explore":
		name := flags.String("scenario", "", "built-in scenario to explore (default collector)")
		test := flags.String("test", "", "top-level Go test that registers an Everett scenario")
		pkg := flags.String("package", "", "Go package containing --test (default current package)")
		flags.Func("format", "output format: json, text, or trace", func(value string) error {
			switch value {
			case "json", "text", "trace":
				format = value
				return nil
			default:
				return fmt.Errorf("unknown output format %q (use json, text, or trace)", value)
			}
		})
		policy := flags.String("policy", "uniform", "uniform or guided")
		flags.StringVar(&request.Output, "output", ".gosim/findings", "directory for retained evidence")
		flags.IntVar(&request.Search.Runs, "runs", 5, "maximum worker runs")
		flags.IntVar(&request.Search.Depth, "depth", 2, "maximum decisions per history")
		flags.DurationVar(&request.Search.WallTime, "wall", 5*time.Second, "maximum campaign time")
		flags.Uint64Var(&request.Search.CampaignSeed, "campaign-seed", 1, "host policy seed")
		flags.Int64Var(&request.Search.SimulationSeed, "simulation-seed", 1, "worker simulation seed")
		flags.IntVar(&request.ReductionAttempts, "reduce-attempts", 4, "maximum reduction candidates per finding")
		if err := flags.Parse(args[1:]); err != nil {
			return invalid(err)
		}
		if flags.NArg() != 0 || request.Search.Runs <= 0 || request.Search.Depth < 0 ||
			request.Search.WallTime <= 0 || request.ReductionAttempts < 0 {
			return invalid(errors.New("invalid exploration limits or arguments"))
		}
		if *name != "" && *name != collectorScenario {
			return invalid(fmt.Errorf("unknown scenario %q (available: %s)", *name, collectorScenario))
		}
		if *test != "" && *name != "" {
			return invalid(errors.New("select either --test or --scenario"))
		}
		if *pkg != "" && *test == "" {
			return invalid(errors.New("--package requires --test"))
		}
		request.Search.Policy = replay.Policy(*policy + "-v1")
		if request.Search.Policy != replay.Uniform && request.Search.Policy != replay.Guided {
			return invalid(fmt.Errorf("unknown policy %q", *policy))
		}
		output, err := filepath.Abs(request.Output)
		if err != nil {
			return invalid(err)
		}
		request.Output = output
		if *test == "" {
			request.Search.Input = replay.Scenario{Version: 1, Overlap: &replay.OverlapConfig{Holds: true}}
		} else {
			request.Search.Input.Project = &replay.ProjectTest{Package: *pkg, Name: *test}
		}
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
	if request.Command == "fuzz" {
		return replay.RunProgram(ctx, request)
	}
	project := request.Search.Input.Project
	if request.Command == "replay" {
		inspection := replay.Inspect(request.Artifact)
		if inspection.Artifact == nil {
			return replay.Summary{}, errors.New(inspection.Error)
		}
		if inspection.Artifact.Program != nil {
			return replay.ReplayProgram(ctx, request)
		}
		project = inspection.Artifact.Scenario.Project
	}
	if project != nil {
		return replay.RunProject(ctx, request, *project)
	}

	root, err := os.Getwd()
	if err != nil {
		return replay.Summary{}, err
	}
	module, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || !bytes.HasPrefix(module, []byte("module github.com/jalsol/everett\n")) {
		return replay.Summary{}, errors.New("run explore or replay from the Everett checkout root")
	}
	env := append(os.Environ(), "GOTOOLCHAIN=go1.26.12")
	workerDir := filepath.Join(root, "internal", "replay")
	if request.Command == "explore" {
		if err := prepareExploreWorker(ctx, workerDir, env); err != nil {
			return replay.Summary{}, err
		}
	}

	directory, err := os.MkdirTemp("", "everett-driver-")
	if err != nil {
		return replay.Summary{}, err
	}
	defer os.RemoveAll(directory)
	input, output := filepath.Join(directory, "request.json"), filepath.Join(directory, "response.json")
	data, err := json.Marshal(request)
	if err != nil {
		return replay.Summary{}, err
	}
	if err := os.WriteFile(input, data, 0o600); err != nil {
		return replay.Summary{}, err
	}
	binary := filepath.Join(directory, "driver")
	ctx, cancel := context.WithTimeout(ctx, max(2*time.Minute, request.Search.WallTime+time.Minute))
	defer cancel()
	build := exec.CommandContext(ctx, "go", "test", "-c", "-ldflags=-checklinkname=0", "-o", binary, "./internal/replay")
	build.Env = env
	if out, err := build.CombinedOutput(); err != nil {
		return replay.Summary{}, fmt.Errorf("build native driver: %w: %s", err, strings.TrimSpace(string(out)))
	}
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestEverettDriver$")
	cmd.Dir = workerDir
	cmd.Env = append(env, "EVERETT_DRIVER_REQUEST="+input, "EVERETT_DRIVER_RESPONSE="+output)
	if out, err := cmd.CombinedOutput(); err != nil {
		return replay.Summary{}, fmt.Errorf("native driver: %w: %s", err, strings.TrimSpace(string(out)))
	}
	data, err = os.ReadFile(output)
	if err != nil {
		return replay.Summary{}, err
	}
	var summary replay.Summary
	if err := json.Unmarshal(data, &summary); err != nil {
		return summary, err
	}
	if summary.Version != 1 || summary.Command != request.Command || summary.ExitCode < 0 || summary.ExitCode > 2 {
		return summary, errors.New("invalid driver response")
	}
	return summary, nil
}

func prepareExploreWorker(ctx context.Context, dir string, env []string) error {
	// GoSim checks the current source closure and build identity, which also
	// catches changes in imported packages, the toolchain, and configuration.
	lookup := exec.CommandContext(ctx, "go", "tool", "gosim", "lookup-test", ".")
	lookup.Dir, lookup.Env = dir, env
	out, err := lookup.CombinedOutput()
	if err == nil {
		return nil
	}
	// The pinned GoSim CLI reports cache misses and invalid artifacts here.
	// Other errors, such as invalid configuration, need their own diagnostics.
	if !bytes.Contains(out, []byte(" unavailable for the selected identity and current sources:")) &&
		!bytes.Contains(out, []byte("gosim: verify prebuilt ")) {
		return fmt.Errorf("look up GoSim worker: %w: %s", err, bytes.TrimSpace(out))
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	fmt.Fprintln(os.Stderr, "Building the GoSim worker for exploration…")
	build := exec.CommandContext(ctx, "go", "tool", "gosim", "build-tests", ".")
	build.Dir, build.Env = dir, env
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("build GoSim worker: %w: %s", err, bytes.TrimSpace(out))
	}
	return nil
}
