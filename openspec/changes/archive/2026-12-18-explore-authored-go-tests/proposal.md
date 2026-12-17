# Proposal

## Why

Existing tests already describe how to exercise a program. Developers and coding agents can extend them with domain-specific inputs and checks while Everett concentrates on exploring reproducible executions.

## What Changes

- Select ordinary Go tests and scenario workloads together with `everett fuzz ./...`. Allow a test name to narrow the selection.
- Vary schedules for both and mutate inputs requested through the scenario SDK.
- **BREAKING** Remove automatic HTTP traffic and direct function calls. A repository without tests gets an actionable empty result.
- Document how to author a workload and run it alongside existing tests.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `repository-exploration` covers discovery, scheduling, evidence and replay for authored tests.
- `http-application-exploration` retires all automatic service exploration requirements. Tests can still use HTTP.

## Impact

Changes CLI selection, disposable worker preparation, campaign scheduling, reports, replay formats and onboarding. Existing generated findings need migration guidance. No coding agent is required at runtime.
