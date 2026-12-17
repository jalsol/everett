## Why
A sampled restart can miss a legal disk image that loses acknowledged data. Workload authors need to explore multiple images at a chosen point and reproduce a failing check.

## What Changes
Add CheckCrashStates to crash a declared node explicitly, check bounded disk outcomes and report coverage and replay evidence.

## Capabilities
### New Capabilities
- `crash-state-checkpoints` covers isolated recovery checks and limits.
### Modified Capabilities
- `scenario-replay` verifies enumerated recovery evidence.

## Impact
Scenario SDK, worker protocol, finding verification, CLI reports, examples and tests. No new dependency.
