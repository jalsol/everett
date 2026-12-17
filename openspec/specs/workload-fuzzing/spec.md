# workload-fuzzing Specification

## Purpose

Explore workload inputs within a fixed budget, using coverage and guidance to choose which cases to mutate.

## Requirements

### Requirement: Fuzzer-supplied inputs
Integer, choice and byte requests SHALL consume one recorded value each, in order. The program controls branching.

#### Scenario: Recorded values replay
- **WHEN** a workload requests three decisions and a saved run replays those decisions
- **THEN** each of the three requests receives the recorded value in the same order

#### Scenario: Program branches on input
- **WHEN** a fuzzed value makes the program take a different internal branch
- **THEN** Everett records the input decision that caused it and does not select the branch itself

### Requirement: Ordinary-test fallback
Plain Go tests SHALL run once with local values and normal assertions without a worker or artifact directory.

#### Scenario: Plain go test
- **WHEN** a developer runs the workload package with `go test` without Everett
- **THEN** the workload runs once with ordinary framework assertions and no external campaign is required

### Requirement: Bounded input mutation
Mutations SHALL preserve valid request types and bounds when replacing or reordering values.

#### Scenario: Out-of-range replacement
- **WHEN** a workload requests a choice from a declared set and the fuzzer mutates that decision
- **THEN** the replacement is a member of the declared set

#### Scenario: Repeated input
- **WHEN** the same input decision list is supplied to a fresh run
- **THEN** the workload consumes the same values even if the simulation seed changes

### Requirement: Evidence-guided exploration
Everett SHALL sample fresh inputs until feedback arrives. Violations SHALL guide mutation alongside periodic fresh samples.

#### Scenario: No evidence yet
- **WHEN** a campaign has no coverage, guidance, fault or property-violation evidence
- **THEN** it requests fresh input tapes with distinct input seeds

#### Scenario: Violation guides a mutation
- **WHEN** a run violates a declared property and the campaign has another run to spend
- **THEN** that run's input decisions are available as a corpus parent for a later mutation

### Requirement: Guidance signals
The SDK SHALL record numeric, boolean and JSON guidance with direction. Guidance SHALL affect priority only.

#### Scenario: Larger value preferred
- **WHEN** a workload reports that a larger queue depth is more interesting
- **THEN** later runs favor input and environment choices associated with larger observed depth

#### Scenario: Guidance is not a violation
- **WHEN** a run reports an extreme guidance value but all required properties are satisfied
- **THEN** the run is not reported as a property violation

### Requirement: Declared coverage points
Workloads and their environment SHALL report named coverage points. Search SHALL use these with input history, faults and check outcomes.

#### Scenario: New point reached
- **WHEN** a later run reaches a coverage point absent from earlier runs
- **THEN** the campaign records the new point and its report distinguishes it from points that were never reached

#### Scenario: Prioritization
- **WHEN** two candidate continuations are available and only one can reach an unexplored point
- **THEN** guided selection favors the unexplored point while still permitting other candidates to be sampled

### Requirement: Reproducible bounded search
Campaigns SHALL expose a campaign seed, simulation seeds and run and time limits. Report remaining work when a limit stops exploration.

#### Scenario: Fixed budget
- **WHEN** two sequential campaigns use identical configuration, seeds and budgets without hitting the host deadline
- **THEN** they produce the same run choices and coverage totals for the same build

#### Scenario: Budget exhausted
- **WHEN** the run budget ends with unexplored input or environment choices
- **THEN** the report identifies the remaining work and marks the campaign incomplete
