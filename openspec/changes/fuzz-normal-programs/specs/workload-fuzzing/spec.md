# Spec Delta

## Purpose

Supply fuzzer-chosen inputs to an ordinary workload, accept guidance about interesting states, and search input and environment choices under reproducible budgets.

## ADDED Requirements

### Requirement: Fuzzer-supplied inputs
A workload SHALL obtain its input values, choices and byte sequences from Everett at the point of use. Each request SHALL consume one recorded decision in order. Replaying a recorded decision list SHALL supply exactly those values while the workload keeps its own branching and application calls.

#### Scenario: Recorded values replay
- **WHEN** a workload requests three decisions and a saved run replays those decisions
- **THEN** each of the three requests receives the recorded value in the same order

#### Scenario: Program branches on input
- **WHEN** a fuzzed value makes the program take a different internal branch
- **THEN** Everett records the input decision that caused it and does not select the branch itself

### Requirement: Ordinary-test fallback
A workload that runs outside an Everett campaign SHALL still execute as an ordinary Go test. The fallback SHALL supply local values, run the test's normal assertions and require no Everett runner, worker or artifact directory.

#### Scenario: Plain go test
- **WHEN** a developer runs the workload package with `go test` without Everett
- **THEN** the workload runs once with ordinary framework assertions and no external campaign is required

### Requirement: Bounded input mutation
The fuzzer SHALL be able to generate later runs by mutating, replacing or reordering earlier input decisions while preserving each request's type and declared range. A mutated decision list SHALL remain a valid input to the same workload.

#### Scenario: Out-of-range replacement
- **WHEN** a workload requests a choice from a declared set and the fuzzer mutates that decision
- **THEN** the replacement is a member of the declared set

#### Scenario: Repeated input
- **WHEN** the same input decision list is supplied to a fresh run
- **THEN** the workload consumes the same values even if the simulation seed changes

### Requirement: Evidence-guided exploration
While a campaign has no novelty evidence, it SHALL sample fresh input tapes from independent input seeds instead of mutating one starting tape. A property violation SHALL count as novelty evidence, and a campaign with evidence SHALL continue to sample fresh candidates while it mutates corpus parents.

#### Scenario: No evidence yet
- **WHEN** a campaign has no coverage, guidance, fault or property-violation evidence
- **THEN** it requests fresh input tapes with distinct input seeds

#### Scenario: Violation guides a mutation
- **WHEN** a run violates a declared property and the campaign has another run to spend
- **THEN** that run's input decisions are available as a corpus parent for a later mutation

### Requirement: Guidance signals
The SDK SHALL accept numeric, boolean and JSON guidance values with a declared direction. Everett SHALL record guidance and SHALL use it only to prioritize later runs, never as a correctness property.

#### Scenario: Larger value preferred
- **WHEN** a workload reports that a larger queue depth is more interesting
- **THEN** later runs favor input and environment choices associated with larger observed depth

#### Scenario: Guidance is not a violation
- **WHEN** a run reports an extreme guidance value but all required properties are satisfied
- **THEN** the run is not reported as a property violation

### Requirement: Declared coverage points
The SDK SHALL let a workload and its environment report explicitly named coverage points. Everett SHALL report which points were reached and use reached points together with input decisions, fault encounters and property outcomes to prioritize exploration.

#### Scenario: New point reached
- **WHEN** a later run reaches a coverage point absent from earlier runs
- **THEN** the campaign records the new point and its report distinguishes it from points that were never reached

#### Scenario: Prioritization
- **WHEN** two candidate continuations are available and only one can reach an unexplored point
- **THEN** guided selection favors the unexplored point while still permitting other candidates to be sampled

### Requirement: Reproducible bounded search
A campaign SHALL expose a campaign seed, simulation seed range, run budget and wall-time budget. Identical inputs, seeds, configuration and budgets SHALL produce the same sequence of choices and the same coverage totals. When a bound stops the campaign, Everett SHALL report the remaining work and SHALL NOT claim completeness.

#### Scenario: Fixed budget
- **WHEN** two sequential campaigns use identical configuration, seeds and budgets without hitting the host deadline
- **THEN** they produce the same run choices and coverage totals for the same build

#### Scenario: Budget exhausted
- **WHEN** the run budget ends with unexplored input or environment choices
- **THEN** the report identifies the remaining work and marks the campaign incomplete
