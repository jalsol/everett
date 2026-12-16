# Proposal

## Why

Everett needs to reproduce a failing Go test and try another ending from the same observed history. A seeded scheduler alone cannot establish that two scenarios shared the same past.

## What Changes

- Establish a laptop-only GoSim experiment using a synthetic record collector and a prebuilt simulation worker.
- Record decisions separately from observed events. Verify exact reruns, shared prefixes and re-evaluation on a changed build as distinct operations.
- Run a repeatability matrix and publish the measurements needed to accept or reject this backend before building the SDK.

## Capabilities

### New Capabilities

- `scenario-replay` — Run bounded histories against a pinned simulation, verify evidence and report the first divergence.

### Modified Capabilities

## Impact

First change in a greenfield repository. Introduces a Go toolchain pin, test harness, backend adapter and artifact schema during implementation. No hardware, external service or patched scheduler is required. Later plans depend on proving this contract.
