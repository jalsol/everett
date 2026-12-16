// everett launches the native replay driver and reports its result as JSON.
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
	"path/filepath"
	"strings"
	"time"

	"github.com/jalsol/everett/internal/replay"
)

func main() {
	summary := dispatch(os.Args[1:])
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(summary); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(summary.ExitCode)
}

func dispatch(args []string) replay.Summary {
	if len(args) == 0 {
		return replay.NewSummary("", 2, "usage: everett explore|inspect|replay")
	}
	command := args[0]
	request := replay.Request{Command: command}
	invalid := func(err error) replay.Summary { return replay.NewSummary(command, 2, err.Error()) }
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	switch command {
	case "inspect":
		if len(args) != 2 {
			return invalid(errors.New("usage: everett inspect ARTIFACT"))
		}
		return replay.Inspect(args[1])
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
		policy := flags.String("policy", "uniform", "uniform or guided")
		faulty := flags.Bool("faulty", false, "exercise the synthetic collector fault")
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
		request.Search.Policy = replay.Policy(*policy + "-v1")
		if request.Search.Policy != replay.Uniform && request.Search.Policy != replay.Guided {
			return invalid(fmt.Errorf("unknown policy %q", *policy))
		}
		output, err := filepath.Abs(request.Output)
		if err != nil {
			return invalid(err)
		}
		request.Output = output
		request.Search.Input = replay.Scenario{Version: 1, Overlap: &replay.OverlapConfig{Faulty: *faulty, Holds: true}}
	default:
		return invalid(fmt.Errorf("unknown command %q", command))
	}
	summary, err := invoke(request)
	if err != nil {
		return invalid(err)
	}
	return summary
}

func invoke(request replay.Request) (replay.Summary, error) {
	root, err := os.Getwd()
	if err != nil {
		return replay.Summary{}, err
	}
	module, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || !bytes.HasPrefix(module, []byte("module github.com/jalsol/everett\n")) {
		return replay.Summary{}, errors.New("run explore or replay from the Everett checkout root")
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
	ctx, cancel := context.WithTimeout(context.Background(), max(2*time.Minute, request.Search.WallTime+time.Minute))
	defer cancel()
	build := exec.CommandContext(ctx, "go", "test", "-c", "-ldflags=-checklinkname=0", "-o", binary, "./internal/replay")
	build.Env = append(os.Environ(), "GOTOOLCHAIN=go1.26.12")
	if out, err := build.CombinedOutput(); err != nil {
		return replay.Summary{}, fmt.Errorf("build native driver: %w: %s", err, strings.TrimSpace(string(out)))
	}
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestEverettDriver$")
	cmd.Dir = filepath.Join(root, "internal", "replay")
	cmd.Env = append(build.Env, "EVERETT_DRIVER_REQUEST="+input, "EVERETT_DRIVER_RESPONSE="+output)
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
