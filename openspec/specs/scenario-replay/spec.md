# scenario-replay Specification

## Purpose

Save the inputs, simulation seed and build identity needed to reproduce a failure and check the same case after a code change.

## Requirements

### Requirement: Program run artifact
A versioned finding SHALL store test, build, toolchain, simulator, seed, ordered inputs, fault profile, lifecycle events, verdicts and checksum. Replay SHALL bypass search.

#### Scenario: Replay after the policy changes
- **WHEN** a saved program run is replayed with the same identity, seed and input decisions after the search policy changes
- **THEN** replay supplies the recorded inputs and environment configuration and does not ask the policy for new choices

#### Scenario: Invalid or oversized program artifact
- **WHEN** a saved program artifact exceeds its declared limit, references an unknown fault class or uses an unsupported version
- **THEN** Everett rejects it before executing the workload and names the invalid field or limit

### Requirement: Program replay verification
Exact replay SHALL match build, simulator, inputs, injected faults, ordered observations, verdicts and a nonempty checksum. Regression SHALL keep seed, inputs and fault profile while allowing code changes. Incomplete runs SHALL never pass.

#### Scenario: Exact reproduction of a violation
- **WHEN** a saved program run that violated a property is replayed exactly on the same build and configuration
- **THEN** Everett reproduces the same input decisions, fault history, property violation and checksum

#### Scenario: Fixed build in regression mode
- **WHEN** the corrected build runs the saved input decisions, seed and fault profile in regression mode
- **THEN** the previously violated property is exercised on the current build with its current outcome and the original evidence remains available

#### Scenario: Truncated program run
- **WHEN** a program worker times out or loses its final observations during replay
- **THEN** Everett reports an incomplete run and does not certify exact or regression success

### Requirement: Durability across restart
Exact replay SHALL verify ordered node transitions. The integration example SHALL check an acknowledged write after restart.

#### Scenario: Lost write
- **WHEN** the example acknowledges a write lost on crash
- **THEN** exact replay reproduces the violation and regression replay exercises the same check successfully after syncing before acknowledgement

### Requirement: Replay explicit crash checkpoints
Replay SHALL regenerate crash states from the workload and seed without persisting simulator handles.

#### Scenario: Exact replay
- **WHEN** the ordered checkpoint summaries or state assertions change
- **THEN** exact replay rejects the mismatch

#### Scenario: Regression replay
- **WHEN** a fix changes the number of possible images
- **THEN** replay permits different counts but requires the same checkpoint targets and budgets and exercises the previously violated recovery property on every checked image

### Requirement: Automatic point replay
Everett SHALL rebuild instrumentation for saved automatic findings, replay the target occurrence and verify the recorded recovery evidence.

#### Scenario: Exact recovery
- **WHEN** a saved automatic finding is replayed on the same build
- **THEN** operation sequence, selected occurrence, state evaluations and checksum must match

#### Scenario: Changed recovery
- **WHEN** the fixed build no longer reaches the selected node and operation sequence
- **THEN** regression replay reports incomplete evidence

### Requirement: Dependency-aware replay
Everett SHALL save the selected module paths with automatic findings and restore that selection without extra flags. Exact replay SHALL bind the finding to the resolved dependency identity and selected build sources independently of the temporary root.

#### Scenario: Fresh preparation
- **WHEN** an unchanged dependency finding is replayed exactly in a different temporary workspace
- **THEN** build and source digests match and Everett verifies the same ordered sites, target, recovery evaluations and checksum

#### Scenario: Dependency drift
- **WHEN** a selected dependency's version or compiled source content changes
- **THEN** exact replay rejects the incompatible build even if the operation sequence is unchanged

#### Scenario: Legacy artifact
- **WHEN** an automatic artifact has no dependency selection
- **THEN** replay uses local-only instrumentation

#### Scenario: Regression loses a dependency occurrence
- **WHEN** regression replay cannot reconstruct the selected scope or reach the recorded node and operation prefix
- **THEN** Everett reports incomplete evidence and cannot claim a fix
