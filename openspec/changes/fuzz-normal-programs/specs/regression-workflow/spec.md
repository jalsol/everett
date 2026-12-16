# Spec Delta

## ADDED Requirements

### Requirement: Program finding commands
Everett SHALL let a developer inspect a saved program finding without executing the target and replay it in exact or regression mode. Inspection SHALL identify the simulation seed, recorded input decisions, fault profile, reached coverage points and all property outcomes, including unevaluated declared properties.

#### Scenario: Inspect without running
- **WHEN** a developer inspects a saved program finding
- **THEN** the report identifies the seed, inputs, faults, coverage and property outcomes without starting the workload

#### Scenario: Actionable replay command
- **WHEN** a program property violation is retained
- **THEN** the finding includes a local command that replays the recorded inputs, seed and fault profile

### Requirement: Program CI result contract
A program campaign SHALL distinguish satisfied required properties, reproduced violations and incomplete results. A required property violation SHALL exit as a violation, an unexercised required property or truncated run SHALL exit as incomplete, and additional coverage with all required properties satisfied SHALL succeed.

#### Scenario: Property violation
- **WHEN** a program run violates a required property and the finding is confirmed
- **THEN** Everett reports a violation, its replay command and the retained artifact location

#### Scenario: Unexercised required property
- **WHEN** a required Sometimes or Always property is never evaluated and no violation was observed
- **THEN** Everett reports an incomplete result naming that property rather than success
