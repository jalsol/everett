# Spec Delta

## Purpose

Perturb a normal program's deterministic environment with reproducible faults and report exactly which faults the tested execution experienced.

## ADDED Requirements

### Requirement: Versioned fault profile
Environment fuzzing SHALL be configured by a versioned fault profile naming enabled fault classes, their rates or bounds, and whether faults may overlap. A disabled class SHALL NOT be injected. Everett SHALL reject an unknown or unsupported class instead of silently ignoring it.

#### Scenario: Disabled class
- **WHEN** a run uses a profile that disables network faults
- **THEN** no network fault is injected and the report identifies the profile used

#### Scenario: Unsupported class
- **WHEN** a profile names a fault class the selected simulator cannot provide
- **THEN** the campaign is invalid and names the unsupported class before running the workload

### Requirement: Deterministic fault schedule
Fault selection and timing SHALL derive from the simulation seed and the fault profile. The same identity, profile and seed SHALL produce the same injected faults in the same order. Changing the seed SHALL produce another valid schedule without changing the recorded input decisions.

#### Scenario: Repeated seed
- **WHEN** the same build, profile, input decisions and seed run twice
- **THEN** both runs inject the same faults at the same virtual times

#### Scenario: Different environment seed
- **WHEN** only the simulation seed changes while the input decisions stay fixed
- **THEN** the workload receives the same inputs but may experience a different schedule and fault history

### Requirement: Simulated fault classes
Faults SHALL act through simulated boundaries: network delivery and partitions, node lifecycle including stop, crash and restart, filesystem durability and access behavior, and user-defined fault hooks. Each injected fault SHALL identify its class, target, virtual start and end or duration in the report.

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
A workload SHALL be able to pause new fault injection before a critical check and resume it afterward. The run SHALL record the pause interval and any already-active fault that remained in effect while paused. Resuming SHALL restore injection from the deterministic schedule.

#### Scenario: Check during pause
- **WHEN** a workload pauses faults, performs a consistency check and resumes
- **THEN** no new fault starts during the paused interval and the report identifies the check's property evidence separately from fault events

#### Scenario: Active fault during pause
- **WHEN** a fault is already in effect when injection is paused
- **THEN** the report shows that fault as active during the pause rather than pretending the environment was clean

### Requirement: User-defined fault hooks
A workload SHALL be able to register a Go fault hook invoked at seeded points in the simulated environment. A hook SHALL be able to use simulated dependency controls and SDK randomness, and Everett SHALL record its name, target and invocation outcome.

#### Scenario: Custom disruption
- **WHEN** a registered hook disrupts an application dependency during a run
- **THEN** the run records the hook invocation and any program behavior that follows without treating the hook itself as an application fault

#### Scenario: Hook failure
- **WHEN** a fault hook returns an error or panics in the simulated worker
- **THEN** Everett reports the run as incomplete and does not attribute the hook failure to a property violation
