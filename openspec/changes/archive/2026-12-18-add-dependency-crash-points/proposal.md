# Proposal

## Why

Applications that delegate persistence to a Go library can produce zero automatic crash points. A two-module experiment observed all three storage operations and reproduced the same finding twice in fresh workspaces using stock GoSim.

## What Changes

- Allow automatic campaigns to select external modules by import path alongside local code.
- Instrument private copies and identify dependency sites in the existing ordered trace.
- Save the selection with findings and reconstruct it during replay.
- Preserve local-only defaults and the existing GoSim runtime and crash semantics.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `automatic-crash-points` extends discovery to explicitly selected reachable modules.
- `scenario-replay` restores dependency selection and checks source identity across workspaces.

## Impact

Changes affect Everett CLI parsing, workspace preparation, typed instrumentation, artifact metadata, replay, tests and documentation. No GoSim patches or application edits are required.
