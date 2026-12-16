# Implementation checklist

Run `go test ./...` from the repository root. See the [design](design.md) for context.

## 1. Workload SDK and local fallback

- [x] 1.1 Declare workload inputs, checks, events, guidance and fault controls. Test all five check kinds.
- [x] 1.2 Test plain Go fallback and the worker's bounded response.
- [x] 1.3 Test ordered input generation, mutation, replay and exhaustion.
- [x] 1.4 Reject invalid versions, missing fields and truncated or oversized messages.

## 2. Simulated external worker and fuzz command

- [x] 2.1 Resolve an external test package and diagnose missing GoSim setup.
- [x] 2.2 Isolate each run. Test seed repeatability, identity, timeouts and missing responses.
- [x] 2.3 Test fuzz flags, budgets, output and argument errors.
- [x] 2.4 Verify the setup guide in a clean module.

## 3. Environment faults

- [x] 3.1 Validate fault profiles against enabled features and record injections.
- [x] 3.2 Test repeatable network, node and filesystem disruptions.
- [x] 3.3 Test pauses, active faults and hook errors or panics.
- [x] 3.4 Document fault options, limits and required features.

## 4. Assertion evaluation and campaign semantics

- [x] 4.1 Test all five checks across runs and interrupted campaigns.
- [x] 4.2 Report skipped checks and reject duplicate or conflicting IDs.
- [x] 4.3 Verify the SDK examples and check rules.

## 5. Search, findings and replay

- [x] 5.1 Test deterministic parent selection, input mutation, budgets and remaining work.
- [x] 5.2 Confirm twice, save evidence and test inspection and size limits.
- [x] 5.3 Test exact replay, changed builds, mismatches and incomplete evidence.
- [x] 5.4 Verify CLI exit codes and replay commands.
- [x] 5.5 Check the CI guide against a saved case.
- [x] 5.6 Test fresh inputs before feedback, mutation after violations and periodic fresh inputs.

## 6. Example and end-to-end verification

- [x] 6.1 Verify the external example locally, under fuzzing and after the fix.
- [x] 6.2 Check the README and manual commands and links.
- [x] 6.3 Test the full workflow in a temporary module without a published release.
- [x] 6.4 Remove obsolete action APIs, examples, commands, tests, specs and CI.
