# regression-workflow Specification

## Purpose

Turn a reproducible finding into a compact local regression fixture and an actionable result for continuous testing.

## Requirements

### Requirement: Verified history reduction
Everett SHALL retain the original evidence and reduce a failing scenario within a configurable attempt budget. It SHALL accept a shorter history only if it remains valid and reproduces the same property violation with the same affected fixture data and trigger. It SHALL report the achieved reduction without claiming global minimality.

#### Scenario: Removing a prerequisite
- **WHEN** a candidate omits the start of an operation whose checkpoint it awaits
- **THEN** Everett discards the invalid candidate and keeps the last verified history

#### Scenario: Different failure
- **WHEN** a shorter candidate times out or violates another guarantee
- **THEN** the original finding remains unchanged and that candidate cannot become its regression fixture

### Requirement: Developer commands
The developer SHALL be able to explore a registered fixture, inspect recorded decisions alongside observations without executing the target, and replay a saved run in exact or regression mode. Reports SHALL identify all required property outcomes and a reproducible local command for each retained finding.

#### Scenario: Fix verification
- **WHEN** a developer replays the reduced collector case in regression mode against the corrected fixture
- **THEN** the report shows the preservation check exercised and passing and keeps the original failing trace available for inspection

### Requirement: CI result contract
The commands SHALL emit a versioned machine-readable summary and distinct statuses for successful required checks, reproduced application violations, and incomplete or invalid evaluations. Novel behavior alone SHALL NOT fail a check.

#### Scenario: Incomplete evidence
- **WHEN** the only evidence for a required guarantee is an unreached trigger or a truncated trace
- **THEN** the CI result is incomplete and identifies that guarantee

#### Scenario: New behavior
- **WHEN** a campaign observes a new transition and all required properties are exercised and satisfied
- **THEN** CI reports success with the additional coverage

#### Scenario: Reproducible data loss
- **WHEN** the faulty fixture loses B and an independent replay reproduces the same preservation violation
- **THEN** CI reports a violation, its replay command and the retained artifact location
