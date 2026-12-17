## Why
Explicit checkpoints require authors to predict where recovery fails. Everett can observe application file calls during a normal execution and replay bounded prefixes without changing GoSim.

## What Changes
Add opt-in typed instrumentation of prepared source, a node recovery callback, bounded discovery and crash runs, reports and replay.

## Capabilities
### New Capabilities
- `automatic-crash-points` explores successful file operations in a named workload.
### Modified Capabilities
- `scenario-replay` rebuilds instrumentation and verifies the selected point.

## Impact
Everett CLI, workspace preparation, scenario SDK, worker protocol, campaign scheduling and findings. Original application files and GoSim stay unchanged.
