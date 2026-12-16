package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/jalsol/everett/internal/replay"
)

func renderExploration(summary replay.Summary, executable string, trace bool) string {
	if summary.Repository != nil {
		return renderRepositoryExploration(summary, executable, trace)
	}
	if summary.Artifact != nil && summary.Artifact.Repo != nil {
		repository := summary.Artifact.Repo
		var out strings.Builder
		fmt.Fprintf(&out, "Repository artifact: %s\n", repository.Target.ID)
		fmt.Fprintf(&out, "Origin: %s\n", repository.Target.Origin)
		fmt.Fprintf(&out, "Case: %s seed %d\n", repository.Case.Kind, repository.Case.Seed)
		fmt.Fprintf(&out, "Source digest: %s\n", repository.SourceDigest)
		fmt.Fprintf(&out, "Harness digest: %s\n", repository.HarnessDigest)
		if repository.FailureClass != "" {
			fmt.Fprintf(&out, "Failure: %s %s\n", repository.FailureClass, repository.FailureSignature)
		}
		fmt.Fprintf(&out, "Resolved requests: %d\n", len(repository.Resolved))
		for _, request := range repository.Resolved {
			fmt.Fprintf(&out, "  %s %s -> %d %s\n", request.Method, request.Path, request.Status, request.Error)
		}
		if trace {
			for _, event := range repository.Events {
				fmt.Fprintf(&out, "  Event: %s %s\n", event.Kind, event.Route)
			}
		}
		return out.String()
	}
	var out strings.Builder
	if summary.Program != nil {
		fmt.Fprintf(&out, "Program: %s in %s\n", summary.Program.Project.Name, summary.Program.Project.Package)
		fmt.Fprintf(&out, "Runs: %d (stop: %s, remaining: %d)\n", summary.Program.Runs, summary.Program.Stop, summary.Program.Remaining)
		for _, history := range summary.Program.Histories {
			if history.Error != "" {
				fmt.Fprintf(&out, "  seed %d incomplete: %s\n", history.Seed, history.Error)
				continue
			}
			fmt.Fprintf(&out, "  seed %d: %d decisions, %d evaluations\n", history.Seed, len(history.Decisions), len(history.Evaluations))
		}
		for _, verdict := range summary.Verdicts {
			status := "unexercised"
			if verdict.Property != nil {
				status = string(verdict.Property.Status)
			}
			fmt.Fprintf(&out, "  %s: %s\n", verdict.Name, status)
		}
	}
	if summary.ExitCode == 0 {
		fmt.Fprintln(&out, "Program fuzzing finished. All required checks passed.")
	}
	if summary.Error != "" {
		fmt.Fprintf(&out, "Program fuzzing incomplete: %s\n", summary.Error)
	}
	for _, finding := range summary.Findings {
		if !finding.Confirmed {
			fmt.Fprintf(&out, "Unconfirmed finding for %s: %s\n  Evidence: %s\n",
				finding.Signature.Property, finding.Diagnostic, finding.Evidence)
			continue
		}
		fmt.Fprintf(&out, "Confirmed violation of %s\n", finding.Signature.Property)
		if finding.Signature.Detail != "" {
			fmt.Fprintf(&out, "  %s\n", finding.Signature.Detail)
		}
		inspection := replay.Inspect(finding.Artifact)
		if inspection.Artifact == nil {
			fmt.Fprintf(&out, "  Could not read the saved program run: %s\n", inspection.Error)
		} else if program := inspection.Artifact.Program; program != nil {
			fmt.Fprintf(&out, "  Seed: %d\n", program.Seed)
			fmt.Fprintf(&out, "  Decisions: %d\n", len(program.Decisions))
			if program.FaultProfile != nil {
				fmt.Fprintf(&out, "  Fault profile: %d classes, %d injections\n",
					len(program.FaultProfile.Classes), len(program.Faults))
			}
			for _, verdict := range program.Verdicts {
				status := "unexercised"
				if verdict.Property != nil {
					status = string(verdict.Property.Status)
				}
				fmt.Fprintf(&out, "  %s: %s\n", verdict.Name, status)
			}
			if trace {
				for _, event := range program.Events {
					fmt.Fprintf(&out, "  Event: %s\n", event.Name)
				}
				for _, point := range program.Coverage {
					fmt.Fprintf(&out, "  Coverage: %s\n", point.Name)
				}
			}
		}
		fmt.Fprintf(&out, "  Replay: %s replay --mode exact %s\n", shellQuote(executable), shellQuote(finding.Artifact))
	}
	return out.String()
}

func renderRepositoryExploration(summary replay.Summary, executable string, trace bool) string {
	repository := summary.Repository
	var out strings.Builder
	switch {
	case repository.DiscoverOnly:
		fmt.Fprintf(&out, "Repository discovery: %s\n", repository.Pattern)
	case summary.Command == "replay":
		fmt.Fprintf(&out, "Repository replay: %s\n", repository.Pattern)
	default:
		fmt.Fprintf(&out, "Repository fuzzing: %s\n", repository.Pattern)
		fmt.Fprintf(&out, "Runs: %d (budget: %d, stop: %s)\n", repository.Runs, repository.Budget, repository.Stop)
		if repository.PreparationNS > 0 || repository.DiscoveryNS > 0 {
			fmt.Fprintf(&out, "Timing: discovery %s, preparation %s, campaign %s\n",
				timeString(repository.DiscoveryNS), timeString(repository.PreparationNS), timeString(repository.CampaignNS))
		}
	}
	fmt.Fprintf(&out, "Targets: %d\n", len(repository.Targets))
	for _, target := range repository.Targets {
		fmt.Fprintf(&out, "  %s %s", target.Origin, target.ID)
		if repository.DiscoverOnly {
			out.WriteString("\n")
		} else {
			fmt.Fprintf(&out, ": %s", target.Status)
			if target.Reason != "" {
				fmt.Fprintf(&out, " (%s)", target.Reason)
			}
			fmt.Fprintf(&out, " [attempts: %d]\n", target.Attempts)
		}
		for _, route := range target.Routes {
			fmt.Fprintf(&out, "    route %s", route.Route)
			if !repository.DiscoverOnly {
				fmt.Fprintf(&out, " (attempted: %d, reached: %d)", route.Attempted, route.Reached)
			}
			out.WriteString("\n")
		}
	}
	if !repository.DiscoverOnly && len(repository.Routes) > 0 {
		fmt.Fprintln(&out, "Route evidence:")
		for _, route := range repository.Routes {
			fmt.Fprintf(&out, "  %s %s: attempted %d, reached %d\n", route.Package, route.Route, route.Attempted, route.Reached)
		}
	}
	if len(summary.Findings) > 0 {
		fmt.Fprintln(&out, "Findings:")
		for _, finding := range summary.Findings {
			status := "Confirmed"
			if !finding.Confirmed {
				status = "Unconfirmed"
			}
			fmt.Fprintf(&out, "  %s %s finding for %s (%s)\n", status, finding.Origin, finding.Target, finding.FailureClass)
			if finding.Signature.Detail != "" {
				fmt.Fprintf(&out, "    %s\n", finding.Signature.Detail)
			}
			if finding.Diagnostic != "" {
				fmt.Fprintf(&out, "    %s\n", finding.Diagnostic)
			}
			if len(finding.Replay) > 0 {
				fmt.Fprintf(&out, "    Replay: %s replay --mode exact %s\n", shellQuote(executable), shellQuote(finding.Artifact))
			}
		}
	}
	if len(repository.Gaps) > 0 {
		fmt.Fprintf(&out, "Gaps: %d\n", len(repository.Gaps))
		for _, gap := range repository.Gaps {
			fmt.Fprintf(&out, "  %s: %s\n", gapTarget(gap), gap.Reason)
		}
	}
	if summary.Command == "replay" {
		if summary.ExitCode == 0 {
			fmt.Fprintln(&out, "Repository regression replay satisfied.")
		} else if summary.ExitCode == 1 {
			fmt.Fprintln(&out, "Repository replay reproduced the failure.")
		}
	}
	if summary.Error != "" {
		fmt.Fprintf(&out, "Repository result incomplete: %s\n", summary.Error)
	}
	return out.String()
}

func gapTarget(gap replay.RepoGap) string {
	switch {
	case gap.Target != "" && gap.Package != "":
		return gap.Target + " " + gap.Package
	case gap.Target != "":
		return gap.Target
	case gap.Symbol != "":
		return gap.Symbol
	case gap.Package != "":
		return gap.Package
	}
	return "repository"
}

func timeString(nanoseconds int64) string {
	return (time.Duration(nanoseconds)).Round(time.Millisecond).String()
}

func shellQuote(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
}
