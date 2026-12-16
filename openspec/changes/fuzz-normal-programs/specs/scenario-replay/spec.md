# Spec Delta

## ADDED Requirements

### Requirement: Program run artifact
A program finding SHALL record a versioned artifact containing the test identity, build, toolchain and simulator identity, simulation seed, ordered input decisions, fault profile, lifecycle markers, expected property verdicts and execution checksum. Replay SHALL consume those recorded inputs and environment settings without consulting the search policy.

#### Scenario: Replay after the policy changes
- **WHEN** a saved program run is replayed with the same identity, seed and input decisions after the search policy changes
- **THEN** replay supplies the recorded inputs and environment configuration and does not ask the policy for new choices

#### Scenario: Invalid or oversized program artifact
- **WHEN** a saved program artifact exceeds its declared limit, references an unknown fault class or uses an unsupported version
- **THEN** Everett rejects it before executing the workload and names the invalid field or limit

### Requirement: Program replay verification
Exact replay SHALL require a matching build identity, simulator configuration, input decisions, injected faults, ordered observations, property outcomes and nonempty execution checksum. Regression replay SHALL keep the recorded inputs, seed and fault profile while allowing a changed build and assessing its current properties. Incomplete execution SHALL never certify a match.

#### Scenario: Exact reproduction of a violation
- **WHEN** a saved program run that violated a property is replayed exactly on the same build and configuration
- **THEN** Everett reproduces the same input decisions, fault history, property violation and checksum

#### Scenario: Fixed build in regression mode
- **WHEN** the corrected build runs the saved input decisions, seed and fault profile in regression mode
- **THEN** the previously violated property is exercised on the current build with its current outcome and the original evidence remains available

#### Scenario: Truncated program run
- **WHEN** a program worker times out or loses its final observations during replay
- **THEN** Everett reports an incomplete run and does not certify exact or regression success
