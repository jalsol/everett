package main

import (
	"fmt"
	"strings"

	"github.com/jalsol/everett/internal/replay"
)

func renderExploration(summary replay.Summary, executable string, trace bool) string {
	var out strings.Builder
	if r := summary.Repository; r != nil {
		fmt.Fprintf(&out, "%s: %d tests, %d runs\n", r.Pattern, len(r.Targets), r.Runs)
		for _, t := range r.Targets {
			fmt.Fprintf(&out, "  %s.%s: %s (%d runs) %s\n", t.Project.Package, t.Project.Name, t.Status, t.Runs, t.Reason)
		}
		if r.DiscoverOnly {
			return out.String()
		}
	}
	if summary.Program != nil {
		fmt.Fprintf(&out, "Program: %s in %s\n", summary.Program.Project.Name, summary.Program.Project.Package)
		fmt.Fprintf(&out, "Runs: %d (stop: %s, remaining: %d)\n", summary.Program.Runs, summary.Program.Stop, summary.Program.Remaining)
		for _, history := range summary.Program.Histories {
			if history.Error != "" {
				fmt.Fprintf(&out, "  seed %d incomplete: %s\n", history.Seed, history.Error)
				continue
			}
			fmt.Fprintf(&out, "  seed %d: %d decisions, %d evaluations\n", history.Seed, len(history.Decisions), len(history.Evaluations))
			if history.Program != nil {
				if a := history.Program.Auto; a != nil {
					if a.Plan.Target == 0 {
						suffix := ""
						if a.Truncated {
							suffix = " (truncated)"
						}
						fmt.Fprintf(&out, "    discovered %d crash points%s\n", len(a.Points), suffix)
					} else {
						p := a.Points[a.Plan.Target-1]
						fmt.Fprintf(&out, "    crash #%d on %s after %s at %s\n", a.Plan.Target, p.Node, p.Operation, p.Site)
					}
				}
				for i, check := range history.Program.CrashChecks {
					coverage := "partial, limit reached"
					if check.Exhausted {
						coverage = "exhausted"
					}
					fmt.Fprintf(&out, "    checkpoint %d on %s: %d states checked (limit %d, %s)\n", i+1, check.Node, check.Checked, check.MaxStates, coverage)
				}
			}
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
		fmt.Fprintln(&out, finding.Target)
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

func shellQuote(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
}
