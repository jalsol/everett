# Proposal

## Why

Everett's current project workflow makes a harness declare named actions and lets Everett choose their order. That tests a program the harness invented, not a normal program that may fail: a single-threaded program has one statement order, and an autonomous concurrent program owns its own scheduling. The original checkout example exposed this gap because the failure came from the harness swapping two calls.

Antithesis keeps the program autonomous and fuzzes what surrounds it: it supplies workload inputs and runs the program in a deterministic, fault-filled environment, with properties and coverage feedback steering the search. Everett should give ordinary Go programs the same treatment, so a normal Go test can fail because of its inputs or environment rather than because Everett rearranged its calls.

## What Changes

- Add a normal-program test entry point. A top-level Go test runs ordinary application code top to bottom under GoSim. Everett varies simulation seeds and repeats the whole test; it does not select, reorder or inject application operations.
- Add fuzzer-controlled workload inputs. A workload requests values, choices or byte data where it uses them. Everett chooses those requests, records the consumed decisions and can mutate them on later runs. A plain `go test` still executes the workload once with a local fallback.
- Add environment fuzzing. Simulation seeds control scheduler and application randomness, virtual time and simulated I/O. A versioned fault profile enables deterministic network, filesystem and node faults plus user-defined fault hooks. Faults can be paused around properties, and the report identifies enabled and injected faults.
- Add Antithesis-style properties. The SDK supports always, always-or-unreachable, sometimes, reachable and unreachable assertions with stable message identities. Assertions record violations without terminating the program, and every declared property is listed so a never-evaluated property is visible instead of silently passing.
- Add guidance and bounded search. Workloads can emit explicit coverage points and numeric, boolean or JSON guidance. Everett combines them with visited input decisions, fault encounters and property outcomes to choose later runs under reproducible run and time budgets. A finding records the seed, input decisions and fault configuration needed for exact replay.
- Promote this workflow in the documentation and the standalone example repository, and remove the action-order scenario SDK, collector demonstration, discovery path and scenario artifact replay so normal-program fuzzing is Everett's project workflow.

## Capabilities

### New Capabilities

- `program-simulation`: Run an ordinary Go test and workload under a deterministic simulated environment, with repeatable seeds, lifecycle markers and replayable execution identity.
- `workload-fuzzing`: Supply and record workload input decisions, accept guidance and coverage points, and search input and environment choices within reproducible budgets.
- `environment-faults`: Configure, inject, pause and report deterministic environment faults without changing the product's normal control flow.

### Modified Capabilities

- `property-evaluation`: Add the assertion vocabulary, property catalog and campaign-level semantics needed for normal-program fuzzing.
- `scenario-replay`: Record and verify program runs using their seed, input decisions, fault configuration and observed property outcomes.
- `regression-workflow`: Expose program findings through the developer commands and the CI result contract.

## Impact

The work affects the external-project worker path, the CLI and its reports, the `scenario` SDK, test protocol and replay artifacts, and documentation. The previous action-order exploration, its saved artifacts, collector demonstration and scenario replay path are removed. The standalone example repository and its harness changed to a normal-program workload, so its old ordering demonstration was replaced.

This change does not implement Antithesis's snapshot-and-branch hypervisor: the first search operates on deterministic single-history runs that can be repeated with changed inputs and seeds. Compiler-level code coverage, clock skips, thread pauses and CPU modulation are also not part of this slice; the guidance and fault interfaces are designed so those can be added without changing the workload contract.
