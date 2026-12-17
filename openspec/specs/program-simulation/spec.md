# program-simulation Specification

## Purpose

Run Go tests in isolated simulations so developers can reproduce the timing and scheduling conditions that exposed a failure.

## Requirements

### Requirement: Ordinary program execution
Everett SHALL run the selected Go test in a simulated worker. Only the application chooses calls, branches and operation order.

#### Scenario: Sequential flow
- **WHEN** a workload calls discount and then checkout in that source order
- **THEN** every run executes discount before checkout and Everett does not also try the reverse order as a separate operation schedule

#### Scenario: Application-owned concurrency
- **WHEN** a workload starts goroutines, timers or I/O from the application itself
- **THEN** those operations run with the program's own control flow and their interleaving comes from the simulated environment

### Requirement: Repeatable execution identity
Everett SHALL record the test, build digest, toolchain, simulator settings and seed. Matching inputs and identity SHALL reproduce scheduling, time, randomness and simulated I/O.

#### Scenario: Same seed reproduces a run
- **WHEN** the same program, build, simulator configuration and seed run twice in fresh workers
- **THEN** both runs produce the same ordered observations and property outcomes

#### Scenario: Changed build
- **WHEN** a saved run is replayed in exact mode after the program or its build inputs change
- **THEN** Everett rejects the replay instead of treating the new execution as the saved one

### Requirement: Run isolation and incomplete outcomes
Each run SHALL start fresh and enforce wall and virtual time limits. Timeouts, harness crashes and truncated evidence SHALL count as incomplete.

#### Scenario: Virtual timeout
- **WHEN** a run exhausts its simulated deadline before the workload finishes
- **THEN** Everett reports the run as incomplete and does not turn that timeout into an application property violation

#### Scenario: Worker failure
- **WHEN** a worker exits without returning its final observations
- **THEN** Everett reports an incomplete result and does not certify the run as successful

### Requirement: Workload lifecycle markers
Everett SHALL record setup completion and named events in order.

#### Scenario: Setup excluded from the interesting window
- **WHEN** a workload marks setup complete before starting its tested activity
- **THEN** the report identifies the boundary between setup and workload activity and retains later named events in order

#### Scenario: Event with details
- **WHEN** the workload emits a named event with associated values
- **THEN** the event name and values appear in the run evidence without changing the program's control flow
