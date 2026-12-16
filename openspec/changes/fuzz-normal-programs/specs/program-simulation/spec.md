# Spec Delta

## Purpose

Run an ordinary Go program and its workload under a deterministic simulated environment, so a test can fail because of the inputs and environment it received rather than because a harness rearranged its operations.

## ADDED Requirements

### Requirement: Ordinary program execution
Everett SHALL run a selected top-level Go test as an ordinary program inside a deterministic simulated worker. The test SHALL keep its own control flow, call the application directly and evaluate its own outcomes. Everett SHALL select the test, repeat it with seeds and collect evidence; it SHALL NOT choose, reorder or synthesize application operations for this workflow.

#### Scenario: Sequential flow
- **WHEN** a workload calls discount and then checkout in that source order
- **THEN** every run executes discount before checkout and Everett does not also try the reverse order as a separate operation schedule

#### Scenario: Application-owned concurrency
- **WHEN** a workload starts goroutines, timers or I/O from the application itself
- **THEN** those operations run with the program's own control flow and their interleaving comes from the simulated environment

### Requirement: Repeatable execution identity
Each run SHALL have a recorded execution identity containing the test, build digest, toolchain, simulator configuration and simulation seed. The same identity and seed SHALL reproduce the same schedule, virtual times, application random values and simulated I/O. A different identity SHALL require regression mode rather than exact replay.

#### Scenario: Same seed reproduces a run
- **WHEN** the same program, build, simulator configuration and seed run twice in fresh workers
- **THEN** both runs produce the same ordered observations and property outcomes

#### Scenario: Changed build
- **WHEN** a saved run is replayed in exact mode after the program or its build inputs change
- **THEN** Everett rejects the replay instead of treating the new execution as the saved one

### Requirement: Run isolation and incomplete outcomes
Everett SHALL start each run from fresh application state, apply declared wall-time and simulated-time bounds, and classify a timeout, crash of the harness or truncated evidence as an incomplete run. An incomplete run SHALL NOT be reported as a satisfied property.

#### Scenario: Virtual timeout
- **WHEN** a run exhausts its simulated deadline before the workload finishes
- **THEN** Everett reports the run as incomplete and does not turn that timeout into an application property violation

#### Scenario: Worker failure
- **WHEN** a worker exits without returning its final observations
- **THEN** Everett reports an incomplete result and does not certify the run as successful

### Requirement: Workload lifecycle markers
The workload SHALL be able to mark setup completion and named events during a run. Everett SHALL record those markers with the run so setup, tested activity and assertions can be distinguished in reports and search evidence.

#### Scenario: Setup excluded from the interesting window
- **WHEN** a workload marks setup complete before starting its tested activity
- **THEN** the report identifies the boundary between setup and workload activity and retains later named events in order

#### Scenario: Event with details
- **WHEN** the workload emits a named event with associated values
- **THEN** the event name and values appear in the run evidence without changing the program's control flow
