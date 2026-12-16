package main

import (
	"fmt"
	"strings"

	"github.com/jalsol/everett/internal/replay"
	"github.com/jalsol/everett/internal/replay/collectorscenario"
	"github.com/jalsol/everett/scenario"
)

func renderExploration(summary replay.Summary, executable string, trace bool) string {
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
	if summary.Campaign != nil {
		if project := summary.Campaign.Project; project != nil {
			fmt.Fprintf(&out, "Scenario: %s in %s\n", project.Name, project.Package)
		} else {
			fmt.Fprintf(&out, "Scenario: %s\n", collectorScenario)
		}
	}
	if summary.ExitCode == 0 {
		fmt.Fprintln(&out, "Exploration finished. All required checks passed.")
	}
	if summary.Error != "" {
		fmt.Fprintf(&out, "Exploration incomplete: %s\n", summary.Error)
		if summary.Campaign != nil {
			for _, history := range summary.Campaign.Histories {
				if history.Rejection != "" {
					fmt.Fprintf(&out, "  %s\n", history.Rejection)
					break
				}
			}
		}
	}
	for _, finding := range summary.Findings {
		if !finding.Confirmed {
			fmt.Fprintf(&out, "Unconfirmed finding for %s: %s\n  Evidence: %s\n",
				finding.Signature.Property, finding.Diagnostic, finding.Evidence)
			continue
		}

		fmt.Fprintf(&out, "Confirmed violation of %s\n", finding.Signature.Property)
		if len(finding.Signature.Affected) != 0 {
			fmt.Fprintf(&out, "  Affected records %v\n", finding.Signature.Affected)
		}
		if finding.Signature.Detail != "" {
			fmt.Fprintf(&out, "  %s\n", finding.Signature.Detail)
		}
		inspection := replay.Inspect(finding.Artifact)
		if inspection.Artifact == nil {
			fmt.Fprintf(&out, "  Could not read the saved sequence: %s\n", inspection.Error)
		} else {
			artifact := inspection.Artifact
			if program := artifact.Program; program != nil {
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
			} else {
				actions := make([]string, 0, len(artifact.Scenario.Decisions))
				for _, decision := range artifact.Scenario.Decisions {
					actions = append(actions, decisionText(decision))
				}
				fmt.Fprintf(&out, "  Order: %s\n", strings.Join(actions, " -> "))
				if trace {
					fmt.Fprintln(&out, "  Recorded events")
					operations := make(map[scenario.ID]string)
					for _, record := range artifact.Expected.Records {
						fmt.Fprintf(&out, "    %d. %s\n", record.Sequence, traceLine(record, operations))
					}
				}
				if peer := inspection.PeerEvidence; peer != nil && peer.FollowUpUploads != nil {
					fmt.Fprintf(&out, "  Follow-up expected %v, received %v\n", peer.ExpectedFollowUp, peer.FollowUpUploads)
				}
			}
		}
		fmt.Fprintf(&out, "  Replay: %s replay --mode exact %s\n", shellQuote(executable), shellQuote(finding.Artifact))
	}
	return out.String()
}

func decisionText(decision replay.Decision) string {
	if decision.Record == "" {
		return decision.Action
	}
	return decision.Action + " " + decision.Record
}

func traceLine(record replay.Record, operations map[scenario.ID]string) string {
	if record.Chosen != nil {
		return "Choose " + decisionText(*record.Chosen)
	}
	if boundary := record.Boundary; boundary != nil {
		return fmt.Sprintf("Options at decision %d: %s", boundary.ID, strings.Join(boundary.Choices, " or "))
	}
	if record.Observation == nil {
		return "Record details unavailable"
	}
	if record.Observation.Event == nil {
		return fmt.Sprintf("%s %v", record.Observation.Kind, record.Observation.Records)
	}
	event := *record.Observation.Event
	id := event.Occurrence.Operation
	switch event.Kind {
	case "start":
		operations[id] = event.Occurrence.Name
		return fmt.Sprintf("Started %s #%d", operations[id], id.Number)
	case "complete":
		return fmt.Sprintf("Returned from %s #%d", operations[id], id.Number)
	case "join":
		return fmt.Sprintf("Coordinator saw %s #%d finish", operations[id], id.Number)
	}
	if event.Kind == "release" && event.Occurrence.Name == collectorscenario.Prepared {
		return "Peer reply released"
	}
	if event.Kind != "milestone" {
		return strings.TrimSpace(event.Kind + " " + event.Occurrence.Name)
	}
	switch event.Occurrence.Name {
	case collectorscenario.Accepted:
		return "Collector accepted " + event.Fields["record"]
	case collectorscenario.Uploaded:
		return batchText(event, "Peer received")
	case collectorscenario.Prepared:
		if event.Held {
			return "Peer held its reply"
		}
	case collectorscenario.Acknowledged:
		return batchText(event, "Peer acknowledged")
	case collectorscenario.Completed:
		return "First sync finished"
	case collectorscenario.WindowOpened:
		return "Follow-up sync started"
	case collectorscenario.WindowClosed:
		return "Follow-up sync finished"
	}
	return event.Occurrence.Name
}

func batchText(event scenario.Event, action string) string {
	records, err := collectorscenario.BatchRecords(event)
	if err != nil {
		return action + " a batch with unavailable records"
	}
	return fmt.Sprintf("%s %v", action, records)
}

func shellQuote(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
}
