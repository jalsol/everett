# environment-faults Specification

## Purpose

Test how a workload handles network, filesystem and machine failures by injecting faults on a repeatable schedule.

## Requirements

### Requirement: Versioned fault profile
A versioned profile SHALL set enabled classes, rates, bounds and overlap. Everett SHALL skip disabled classes and reject unknown or unsupported ones.

#### Scenario: Disabled class
- **WHEN** a run uses a profile that disables network faults
- **THEN** no network fault is injected and the report identifies the profile used

#### Scenario: Unsupported class
- **WHEN** a profile names a fault class the selected simulator cannot provide
- **THEN** the campaign is invalid and names the unsupported class before running the workload

### Requirement: Deterministic fault schedule
The simulation seed and profile SHALL determine fault order and timing independently of workload inputs.

#### Scenario: Repeated seed
- **WHEN** the same build, profile, input decisions and seed run twice
- **THEN** both runs inject the same faults at the same virtual times

#### Scenario: Different environment seed
- **WHEN** only the simulation seed changes while the input decisions stay fixed
- **THEN** the workload receives the same inputs but may experience a different schedule and fault history

### Requirement: Simulated fault classes
GoSim SHALL support network disruption, node stop/crash/restart, filesystem faults and hooks. Record each class, target and virtual interval.

#### Scenario: Network partition
- **WHEN** a partition fault separates two communicating simulated nodes for its declared duration
- **THEN** communication across the partition is disrupted while each side can still communicate internally, and the report records the partition interval

#### Scenario: Node crash and restart
- **WHEN** a node fault crashes a simulated node and later restarts it
- **THEN** the node's prior execution stops, a fresh process state begins on restart and both events appear in the fault history

#### Scenario: Filesystem disruption
- **WHEN** a filesystem fault makes a write fail or drops unsynced state
- **THEN** the program observes the configured failure behavior and the report records the affected operation or node

### Requirement: Pausing faults around checks
Pausing SHALL block new injections and record the interval and active faults. Resuming SHALL restore the seeded schedule.

#### Scenario: Check during pause
- **WHEN** a workload pauses faults, performs a consistency check and resumes
- **THEN** no new fault starts during the paused interval and the report identifies the check's property evidence separately from fault events

#### Scenario: Active fault during pause
- **WHEN** a fault is already in effect when injection is paused
- **THEN** the report shows that fault as active during the pause rather than pretending the environment was clean

### Requirement: User-defined fault hooks
Go hooks SHALL have access to simulated dependencies and SDK randomness. Record each hook's name, target and outcome.

#### Scenario: Custom disruption
- **WHEN** a registered hook disrupts an application dependency during a run
- **THEN** the run records the hook invocation and any program behavior that follows without treating the hook itself as an application fault

#### Scenario: Hook failure
- **WHEN** a fault hook returns an error or panics in the simulated worker
- **THEN** Everett reports the run as incomplete and does not attribute the hook failure to a property violation

### Requirement: Paired node outages
Everett SHALL pair a node or filesystem crash with a seeded timed restart and record node, generation, virtual time and transition including unexpected exits and errors.

#### Scenario: Paused outage
- **WHEN** injections pause after a paired crash
- **THEN** the restart still occurs on expiry and the new generation is observable

#### Scenario: Missing recovery
- **WHEN** restart fails or the workload ends during the outage
- **THEN** the run cannot pass

#### Scenario: Node error
- **WHEN** a node returns an error during a run
- **THEN** the report identifies the node and error and the run cannot pass
