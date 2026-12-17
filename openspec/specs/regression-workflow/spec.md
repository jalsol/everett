# regression-workflow Specification

## Purpose

Let developers and CI jobs inspect findings, verify fixes and distinguish confirmed failures from incomplete runs.

## Requirements

### Requirement: Program finding commands
Everett SHALL inspect saved cases offline and offer exact and regression replay.

#### Scenario: Inspect without running
- **WHEN** a developer inspects a saved program finding
- **THEN** the report identifies the seed, inputs, faults, coverage and property outcomes without starting the workload

#### Scenario: Actionable replay command
- **WHEN** a program property violation is retained
- **THEN** the finding includes a local command that replays the recorded inputs, seed and fault profile

### Requirement: Program CI result contract
Campaigns SHALL return 0 for satisfied requirements, 1 for confirmed violations and 2 for incomplete results. Extra coverage alone SHALL preserve success.

#### Scenario: Property violation
- **WHEN** a program run violates a required property and the finding is confirmed
- **THEN** Everett reports a violation, its replay command and the retained artifact location

#### Scenario: Unexercised required property
- **WHEN** a required Sometimes or Always property is never evaluated and no violation was observed
- **THEN** Everett reports an incomplete result naming that property rather than success
