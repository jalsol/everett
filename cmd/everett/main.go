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
	"strings"
	"time"

	"github.com/jalsol/everett/internal/replay"
	"github.com/jalsol/everett/internal/testprotocol"
)

const (
	defaultRuns           = 5
	defaultWall           = 5 * time.Second
	repositoryDefaultRuns = 100
	repositoryDefaultWall = 5 * time.Minute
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
		return replay.NewSummary("", 2, "usage: everett fuzz|discover|inspect|replay"), format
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
		test := flags.String("test", "", "top-level Go test")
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
		flags.IntVar(&program.Runs, "runs", defaultRuns, "maximum worker runs")
		flags.DurationVar(&program.WallTime, "wall", defaultWall, "maximum campaign time")
		flags.Uint64Var(&program.CampaignSeed, "campaign-seed", 1, "host policy and fresh input seed")
		flags.Uint64Var(&program.InputSeed, "input-seed", 0, "base input decision seed (default campaign seed)")
		points := flags.String("crash-points", "", "auto to target filesystem calls")
		deps := flags.String("crash-deps", "", "comma-separated external module paths for automatic crash points")
		maxPoints := flags.Int("max-crash-points", 32, "maximum mutation occurrences per discovery")
		maxStates := flags.Uint64("max-crash-states", 64, "maximum filesystem images per crash")
		faultProfilePath := flags.String("fault-profile", "", "JSON fault profile file")
		positionals, err := parseInterspersed(flags, args[1:])
		if err != nil {
			return invalid(err)
		}
		if len(positionals) > 1 {
			return invalid(errors.New("fuzz accepts one package pattern"))
		}
		pattern := ""
		if len(positionals) == 1 {
			pattern = positionals[0]
		}
		if pattern == "" && *test == "" {
			return invalid(errors.New("fuzz requires --test TestName or a package pattern, plus positive --runs and --wall limits"))
		}
		if pattern != "" && *pkg != "" {
			return invalid(errors.New("fuzz accepts a package pattern without --package; use --package with --test for a named workload"))
		}
		explicit := make(map[string]bool)
		flags.Visit(func(flag *flag.Flag) { explicit[flag.Name] = true })
		if explicit["crash-deps"] {
			if *points != "auto" {
				return invalid(errors.New("--crash-deps requires --crash-points auto"))
			}
			paths, err := replay.ParseCrashDeps(*deps)
			if err != nil {
				return invalid(err)
			}
			program.CrashDeps = paths
		}
		if *points != "" {
			if *points != "auto" || *test == "" || *faultProfilePath != "" {
				return invalid(errors.New("--crash-points auto requires --test and no fault profile"))
			}
			program.Auto = &testprotocol.AutoPlan{MaxPoints: *maxPoints, MaxStates: *maxStates}
			if err := program.Auto.Validate(); err != nil {
				return invalid(err)
			}
			if !explicit["runs"] {
				program.Runs = *maxPoints + 1
			}
			if !explicit["wall"] {
				program.WallTime = repositoryDefaultWall
			}
			if program.Runs < 2 {
				return invalid(errors.New("automatic exploration needs at least two runs for discovery and recovery"))
			}
		} else if explicit["max-crash-points"] || explicit["max-crash-states"] {
			return invalid(errors.New("crash limits require --crash-points auto"))
		}
		if pattern != "" && program.Auto == nil {
			if !explicit["runs"] {
				program.Runs = repositoryDefaultRuns
			}
			if !explicit["wall"] {
				program.WallTime = repositoryDefaultWall
			}
		}
		autoRuns := pattern != "" && program.Auto == nil && !explicit["runs"]
		if program.Runs <= 0 || program.WallTime <= 0 {
			return invalid(errors.New("fuzz requires positive --runs and --wall limits"))
		}
		seeds, err := replay.ParseSimulationSeeds(*seedSpec)
		if err != nil {
			return invalid(err)
		}
		selectedPolicy := replay.Policy(*policy + "-v1")
		if selectedPolicy != replay.Uniform && selectedPolicy != replay.Guided {
			return invalid(fmt.Errorf("unknown policy %q", *policy))
		}
		output, err := filepath.Abs(program.Output)
		if err != nil {
			return invalid(err)
		}
		program.Seeds = seeds
		program.Policy = selectedPolicy
		program.Output = output
		var profile *testprotocol.FaultProfile
		if *faultProfilePath != "" {
			data, err := os.ReadFile(*faultProfilePath)
			if err != nil {
				return invalid(err)
			}
			decoded, err := testprotocol.DecodeFaultProfile(data)
			if err != nil {
				return invalid(err)
			}
			profile = &decoded
		}
		if pattern == "" {
			pattern = *pkg
			if pattern == "" {
				pattern = "."
			}
		}
		if !explicit["seeds"] {
			program.Seeds = nil
		}
		program.Project.Name = *test
		program.FaultProfile = profile
		request.Repository = &replay.RepositoryRequest{
			Pattern: pattern, ProgramRequest: program,
			AutoRuns: autoRuns,
		}
	case "discover":
		test := flags.String("test", "", "exact Go test name")
		flags.Func("format", "output format: json or text", func(value string) error {
			switch value {
			case "json", "text", "trace":
				format = value
				return nil
			default:
				return fmt.Errorf("unknown output format %q (use json, text, or trace)", value)
			}
		})
		positionals, err := parseInterspersed(flags, args[1:])
		if err != nil {
			return invalid(err)
		}
		if len(positionals) != 1 {
			return invalid(errors.New("usage: everett discover [--format json|text|trace] PACKAGE_PATTERN"))
		}
		request.Repository = &replay.RepositoryRequest{Pattern: positionals[0], DiscoverOnly: true, ProgramRequest: replay.ProgramRequest{Project: replay.ProjectTest{Name: *test}}}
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
	case "fuzz", "discover":
		if request.Repository == nil {
			return replay.Summary{}, errors.New("discover requires a package pattern")
		}
		return replay.RunRepository(ctx, *request.Repository)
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

func parseInterspersed(flags *flag.FlagSet, args []string) ([]string, error) {
	var flagArgs, positionals []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			positionals = append(positionals, args[index+1:]...)
			break
		}
		if len(arg) <= 1 || arg[0] != '-' {
			positionals = append(positionals, arg)
			continue
		}
		name := strings.TrimLeft(arg, "-")
		if equals := strings.IndexByte(name, '='); equals >= 0 {
			name = name[:equals]
		}
		flagValue := flags.Lookup(name)
		if flagValue == nil {
			return nil, fmt.Errorf("flag provided but not defined: -%s", name)
		}
		flagArgs = append(flagArgs, arg)
		if strings.Contains(arg, "=") || isBoolFlag(flagValue.Value) {
			continue
		}
		if index+1 >= len(args) {
			return nil, fmt.Errorf("flag needs an argument: -%s", name)
		}
		index++
		flagArgs = append(flagArgs, args[index])
	}
	if err := flags.Parse(flagArgs); err != nil {
		return nil, err
	}
	return positionals, nil
}

type boolFlagValue interface {
	IsBoolFlag() bool
}

func isBoolFlag(value flag.Value) bool {
	boolean, ok := value.(boolFlagValue)
	return ok && boolean.IsBoolFlag()
}
