# crash-state-checkpoints Specification

## Purpose
Check recovery against bounded filesystem outcomes at a workload-selected crash point.

## Requirements

### Requirement: Explicit crash checkpoint
CheckCrashStates SHALL crash a running declared node, leave it down and run a recovery callback on each enumerated image in a fresh simulated machine.

#### Scenario: Multiple images
- **WHEN** a checkpoint yields several images
- **THEN** each callback starts with its own restored disk and its assertions identify the checkpoint and state

#### Scenario: Invalid check
- **WHEN** the target is unavailable, fs is disabled, scheduled faults are configured, the budget is zero or the callback fails
- **THEN** the run is incomplete even if the caller ignores the error

### Requirement: Bounded enumeration
Everett SHALL report the budget, checked count and whether enumeration completed.

#### Scenario: Limit reached
- **WHEN** another image exists after the budget is spent
- **THEN** the report identifies partial coverage and retains violations in checked states
