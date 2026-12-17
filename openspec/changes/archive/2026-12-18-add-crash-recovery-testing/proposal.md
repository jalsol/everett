## Why
An independent restart can occur before a crash. A recovery test needs a reproducible outage and evidence that it read from the next boot.

## What Changes
Pair crash and restart, observe node lifetimes and exercise acknowledged writes through replay.

## Capabilities
### New Capabilities
None.
### Modified Capabilities
- `environment-faults` adds paired outages and node observations.
- `scenario-replay` verifies recovery evidence.

## Impact
Scenario SDK, fault validation, findings, documentation and a GoSim integration example. Existing independent classes remain available.
