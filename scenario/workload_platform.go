package scenario

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jalsol/everett/internal/testprotocol"
)

func runWorkloadPlatform(t *testing.T, ctx context.Context, workload Workload, requestText string) {
	t.Helper()
	request, err := testprotocol.DecodeWorkloadRequest([]byte(requestText))
	if err != nil {
		// The runner validates requests before launching a worker. A malformed
		// request never executes the workload.
		t.Fatal(err)
	}
	response, err := executeWorkloadPlatform(ctx, workload, request)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := testprotocol.FrameWorkloadResponse(response)
	if err != nil {
		// Keep one bounded marked response even when evidence overflowed.
		fallback := testprotocol.WorkloadResponse{
			Version: testprotocol.WorkloadVersion, Test: request.Test,
			Properties: response.Properties,
			Invalid:    "workload response could not be encoded: " + err.Error(),
		}
		frame, err = testprotocol.FrameWorkloadResponse(fallback)
		if err != nil {
			t.Fatal(err)
		}
		response = fallback
	}
	if _, err := os.Stdout.Write(frame); err != nil {
		t.Fatal(err)
	}
}

func executeWorkloadPlatform(ctx context.Context, workload Workload, request testprotocol.WorkloadRequest) (testprotocol.WorkloadResponse, error) {
	run, err := newWorkloadRun(workload, false, nil)
	if err != nil {
		return testprotocol.WorkloadResponse{}, err
	}
	run.tape = newDecisionTape(request.Decisions, request.Mode, request.InputSeed)
	response := testprotocol.WorkloadResponse{
		Version:    testprotocol.WorkloadVersion,
		Test:       request.Test,
		Properties: propertiesToProtocol(run.catalog),
	}
	if !sameCatalog(request.Properties, response.Properties) {
		response.Invalid = "workload property catalog does not match the requested catalog"
	}
	if request.FaultProfile != nil {
		resolved := *request.FaultProfile // FaultProfile is an error-reporting value.
		response.FaultProfile = &resolved
		if err := request.FaultProfile.ValidateFeatures(request.Features); err != nil {
			response.Invalid = err.Error()
		} else if err := validateNodeFaultTargets(*request.FaultProfile, workload.Nodes); err != nil {
			response.Invalid = err.Error()
		}
	} else {
		response.FaultProfile = &testprotocol.FaultProfile{Version: testprotocol.FaultProfileVersion}
	}
	if response.Invalid == "" {
		if err := setWorkloadTimeout(); err != nil {
			response.Invalid = "set workload virtual timeout: " + err.Error()
		}
	}
	if response.Invalid == "" {
		if request.Auto != nil {
			run.auto = newAutoDriver(*request.Auto)
			response.Auto = &run.auto.trace
		}
		nodes, err := startWorkloadNodes(ctx, workload.Nodes, request.Features, run)
		if err != nil {
			response.Invalid = err.Error()
		} else {
			defer nodes.Close()
			run.recovery = recoveryRun{ctx: ctx, nodes: nodes, fs: slices.Contains(request.Features, "fs")}
			run.faults = newFaultController(run, request.FaultProfile, request.Seed, nodes, request.Features)
			if run.faults != nil {
				run.faults.start()
			}
			workloadContext := &WorkloadContext{run: run}
			var runErr error
			if run.auto != nil {
				runErr = run.auto.execute(ctx, workloadContext, workload)
			} else {
				runErr = workload.Run(ctx, workloadContext)
			}
			if run.faults != nil {
				run.faults.stop()
			}
			nodes.observeExits()
			if err := run.invalidErr(); err != nil {
				response.Invalid = err.Error()
			} else if err := run.finishTape(); err != "" {
				response.Invalid = err
			} else if runErr != nil {
				response.Invalid = "workload returned error: " + runErr.Error()
			}
			run.finish()
		}
	}
	if run.tape != nil {
		response.Decisions = run.tape.recorded()
	}
	response.Evaluations = evaluationsToProtocol(run.evaluations)
	response.CrashChecks = run.recovery.checks
	response.Events = eventsToProtocol(run.events)
	response.Coverage = coverageToProtocol(run.coverage)
	response.Guidance = guidanceToProtocol(run.guidance)
	response.Pauses = pausesToProtocol(run.pauses)
	if run.faults != nil {
		response.Faults = faultsToProtocol(run.faults.faults())
	}
	return response, nil
}

func propertiesToProtocol(properties []Property) []testprotocol.Property {
	result := make([]testprotocol.Property, 0, len(properties))
	for _, property := range properties {
		result = append(result, testprotocol.Property{ID: property.ID, Kind: string(property.Kind)})
	}
	return result
}

func propertiesFromProtocol(properties []testprotocol.Property) []Property {
	result := make([]Property, 0, len(properties))
	for _, property := range properties {
		result = append(result, Property{ID: property.ID, Kind: PropertyKind(property.Kind)})
	}
	return result
}

func sameCatalog(left, right []testprotocol.Property) bool {
	if len(left) == 0 {
		return true
	}
	if len(left) != len(right) {
		return false
	}
	kinds := make(map[string]string, len(left))
	for _, property := range left {
		kinds[property.ID] = property.Kind
	}
	for _, property := range right {
		if kinds[property.ID] != property.Kind {
			return false
		}
	}
	return true
}

func evaluationsToProtocol(evaluations []AssertionEvaluation) []testprotocol.Evaluation {
	result := make([]testprotocol.Evaluation, 0, len(evaluations))
	for _, evaluation := range evaluations {
		result = append(result, testprotocol.Evaluation{
			Checkpoint: evaluation.Checkpoint, State: evaluation.State,
			Property: evaluation.Property, Kind: string(evaluation.Kind),
			Condition: evaluation.Condition, Detail: evaluation.Detail, AtNS: evaluation.At.Nanoseconds(),
		})
	}
	return result
}

func eventsToProtocol(events []LifecycleEvent) []testprotocol.LifecycleEvent {
	result := make([]testprotocol.LifecycleEvent, 0, len(events))
	for _, event := range events {
		result = append(result, testprotocol.LifecycleEvent{
			Name: event.Name, Fields: event.Fields, Setup: event.Setup, AtNS: event.At.Nanoseconds(),
		})
	}
	return result
}

func coverageToProtocol(points []CoveragePoint) []testprotocol.CoveragePoint {
	result := make([]testprotocol.CoveragePoint, 0, len(points))
	for _, point := range points {
		result = append(result, testprotocol.CoveragePoint{Name: point.Name, AtNS: point.At.Nanoseconds()})
	}
	return result
}

func guidanceToProtocol(values []GuidanceValue) []testprotocol.GuidanceValue {
	result := make([]testprotocol.GuidanceValue, 0, len(values))
	for _, value := range values {
		result = append(result, testprotocol.GuidanceValue{
			Name: value.Name, Kind: string(value.Kind), Direction: string(value.Direction),
			Number: value.Number, Bool: value.Bool, JSON: value.JSON, AtNS: value.At.Nanoseconds(),
		})
	}
	return result
}

func pausesToProtocol(pauses []FaultPause) []testprotocol.FaultPause {
	result := make([]testprotocol.FaultPause, 0, len(pauses))
	for _, pause := range pauses {
		result = append(result, testprotocol.FaultPause{
			StartNS: pause.Start.Nanoseconds(), EndNS: pause.End.Nanoseconds(), Active: pause.Active,
		})
	}
	return result
}

func faultsToProtocol(faults []testprotocol.FaultInjection) []testprotocol.FaultInjection {
	return faults
}

func validateNodeFaultTargets(profile testprotocol.FaultProfile, nodes []Node) error {
	declared := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		declared[node.Name] = true
	}
	for _, class := range profile.Classes {
		if !strings.HasPrefix(class.Class, "node-") && !strings.HasPrefix(class.Class, "filesystem-") {
			continue
		}
		for _, target := range class.Targets {
			if !declared[target] {
				return fmt.Errorf("%s target %q is not a declared workload machine", class.Class, target)
			}
		}
	}
	return nil
}
