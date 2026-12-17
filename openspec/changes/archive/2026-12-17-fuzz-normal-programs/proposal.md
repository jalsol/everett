# Fuzz ordinary Go tests

## Why

Reordering calls in a test can create a failure the application could never
produce. Keep the application's control flow and vary its inputs and environment.

## What Changes

- Write a Go test with named checks. Run it locally or repeat it under GoSim.
- Generate inputs, vary scheduling and optionally inject faults.
- Save confirmed failures so developers can reproduce them and test fixes.

## Capabilities

### New Capabilities

- [program-simulation](specs/program-simulation/spec.md) runs isolated tests.
- [workload-fuzzing](specs/workload-fuzzing/spec.md) chooses inputs.
- [environment-faults](specs/environment-faults/spec.md) disrupts simulated dependencies.

### Modified Capabilities

- [property-evaluation](specs/property-evaluation/spec.md) combines check results.
- [scenario-replay](specs/scenario-replay/spec.md) verifies saved cases.
- [regression-workflow](specs/regression-workflow/spec.md) defines commands and exit codes.

## Impact

Replace action-based tests and the old explore command with
[workloads and fuzz](../../../docs/user-manual.md). Product code needs no SDK imports.
