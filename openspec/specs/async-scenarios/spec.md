# async-scenarios Specification

## Purpose

Let a Go test overlap operations at documented application boundaries while keeping every coordination decision replayable.

## Requirements

### Requirement: Operation lifecycle
The scenario runner SHALL support Start, Await, Release, Join, Cancel, Observe, AdvanceTime and Restart with deterministic operation identifiers scoped to a machine epoch. Start SHALL return after registration. Join SHALL wait for the terminal outcome. A cancellation request SHALL remain distinct from confirmed cancellation.

#### Scenario: Concurrent collection during sync
- **WHEN** sync A has reached batch preparation and collection B is started and joined before sync A resumes
- **THEN** B reaches completion while A remains active and both operations retain distinct event histories

#### Scenario: Stale handle
- **WHEN** a script attempts to release a completed operation or an unknown checkpoint occurrence
- **THEN** the runner identifies the invalid decision without releasing another operation

### Requirement: Explicit pause semantics
A passive milestone SHALL record progress without awaiting release. An enabled checkpoint SHALL suspend only its participating operation until the matching release or teardown. Await SHALL recognize an already recorded occurrence. Each repeated occurrence SHALL be separately addressable.

#### Scenario: Late waiter
- **WHEN** an operation has already announced its second checkpoint and the coordinator awaits occurrence two
- **THEN** the wait succeeds immediately and release of occurrence one cannot resume occurrence two

#### Scenario: Passive instrumentation
- **WHEN** an operation reports a milestone without an enabled hold
- **THEN** it can finish without any release decision

### Requirement: Bounded coordination and recovery
The runner SHALL bound waits in virtual time, distinguish a scenario blocked by its own hold from a demonstrated application failure, and tear down pending work. Restart SHALL interrupt outstanding handles, distinguish crash from graceful shutdown and assign a fresh epoch.

#### Scenario: Coordinator prevents progress
- **WHEN** the runner joins a held operation that requires a later release from the same runner
- **THEN** it identifies the conflicting hold and reports a scenario deadlock without attributing a defect to the application

#### Scenario: Restart with outstanding work
- **WHEN** a simulated crash interrupts a held sync and the machine restarts
- **THEN** the old handle is interrupted and a late completion cannot satisfy any wait in the new epoch

### Requirement: Evidence of ordering
The runner SHALL emit an ordered event trace with virtual time, machine epoch, operation, occurrence and known causal predecessors. The trace SHALL distinguish observed ordering from explicit synchronization.

#### Scenario: Independent operations
- **WHEN** two operations emit milestones at the same virtual instant without a shared synchronization event
- **THEN** the trace retains the observed sequence without asserting either milestone caused the other
