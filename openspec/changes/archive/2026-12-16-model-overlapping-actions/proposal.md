# Proposal

## Why

A sync operation can accidentally discard a record collected while the previous batch was in flight. Developers need to express that guarantee once and compare overlapping histories without prescribing the order of every goroutine.

## What Changes

- Introduce a small Go test SDK for actions, observations and declared properties on top of `prove-gosim-replay`.
- Separate passive milestones from cooperative checkpoints and track operations across cancellation and reboot.
- Demonstrate two orderings of the same synthetic collector workload and distinguish actual lost data from invalid test coordination.

## Capabilities

### New Capabilities

- `async-scenarios` — Coordinate overlapping operations at application boundaries and record causal relationships.
- `property-evaluation` — Check consistent observations against developer guarantees and disclose missing evidence.

### Modified Capabilities

## Impact

Second change. Depends on the replay acceptance gate. Adds the SDK, an in-simulation coordinator and synthetic test adapters. The host controller remains outside the simulated program. No application runtime fork or automatic source instrumentation.
