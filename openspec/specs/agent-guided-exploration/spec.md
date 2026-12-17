# agent-guided-exploration Specification

## Purpose

Enable coding agents to independently select, exercise and assess correctness properties in Go repositories using Everett.

## Requirements

### Requirement: Independent investigation
The skill SHALL direct the agent to inspect contracts, implementation and existing tests, select behaviors within the user's scope and explain their priority using repository evidence. A broad request SHALL require no user-supplied target or property.

#### Scenario: Repository only
- **WHEN** the user asks the agent to find bugs with Everett in a Go repository
- **THEN** the agent chooses an observable property, identifies its basis and explains which interaction could break it before exercising it

#### Scenario: Focused request
- **WHEN** the user limits the investigation to cancellation in one package
- **THEN** the agent selects relevant cancellation cases within that package

#### Scenario: Ambiguous guarantee
- **WHEN** the implementation suggests a behavior that the contract leaves unspecified
- **THEN** the agent labels it as a hypothesis and does not report a deviation alone as a confirmed application defect

### Requirement: Workload authorship
The skill SHALL direct the agent to discover existing tests, reuse suitable coverage and author runnable Go tests for gaps. Tests SHALL respect API preconditions, check observable outcomes independently of the code under test and release resources.

#### Scenario: Existing regression test
- **WHEN** an ordinary test already exercises the chosen property and only scheduling needs exploration
- **THEN** the agent runs it under Everett without introducing an SDK dependency

#### Scenario: No tests
- **WHEN** discovery finds no tests and the selected property depends on a sequence of varying inputs
- **THEN** the agent writes a scenario workload with bounded decisions and stable property IDs, checks plain Go execution and runs a focused campaign

### Requirement: Bounded refinement
The skill SHALL direct the agent to set finite investigation limits, respect user budgets across iterations and use per-test evidence to determine whether to refine, move on or stop.

#### Scenario: Missing precondition
- **WHEN** a campaign never reaches a contested state and budget remains
- **THEN** the agent adjusts setup or operations to exercise contention and checks whether the next campaign reaches it

#### Scenario: Incomplete execution
- **WHEN** simulation is unsupported, required observations are missing or the budget expires
- **THEN** the agent reports the affected targets and gaps separately from successful checks and confirmed failures

### Requirement: Evidence and replay
The skill SHALL require exact replay on the original build and review of the workload's assumptions before attributing a finding to the application. The agent SHALL report the test, property, expected and observed behavior, evidence location and replay outcome.

#### Scenario: Reproducible workload mistake
- **WHEN** exact replay reproduces a failure caused by violating a documented caller obligation
- **THEN** the agent identifies the workload error and withdraws the application defect claim

#### Scenario: Investigation only
- **WHEN** a confirmed application violation reproduces and no fix was requested
- **THEN** the agent preserves the reproducer and reports the failing interaction and replay command without changing production behavior

#### Scenario: Requested fix
- **WHEN** a fix is requested and applied
- **THEN** the agent checks the saved case in regression mode with compatible inputs and properties and distinguishes that result from any fresh exploration
