# Proposal

## Why

Developers should be able to discover an unexpected ordering without scripting the failing history themselves. Everett needs to turn a reproducible observation into a small regression test that can run on every change.

## What Changes

- Generate valid histories using the action declarations from `model-overlapping-actions` and the replay contract from `prove-gosim-replay`.
- Use observed states and transitions to prioritize alternative outcomes under a fixed budget.
- Retain independent property verdicts, reduce failing histories and expose exploration, inspection and replay to local development and CI.
- Compare guided exploration to a random baseline on the same synthetic workload.

## Capabilities

### New Capabilities

- `scenario-exploration` — Select, verify and measure alternative histories using observed behavior.
- `regression-workflow` — Convert reproducible violations into portable fixtures and report results for developers.

### Modified Capabilities

## Impact

Third change. Adds the native search controller, corpus, developer commands and an offline benchmark. Uses the same simulated worker and property monitors as the SDK. Production device traffic, fleet deployment, autonomous AI agents and runtime-level schedule control are outside the PoC.
