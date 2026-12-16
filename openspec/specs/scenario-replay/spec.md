# scenario-replay Specification

## Purpose

Let developers reproduce an execution locally and verify which observations two alternative histories actually share.

## Requirements

### Requirement: Self-contained replay inputs
Everett SHALL record a versioned artifact containing the test identity, build and replay identity, simulator configuration, simulation seed, initial fixture, ordered decisions with arguments, and separate expected observations, verdicts and execution checksum. Decisions alone SHALL drive replay after initialization.

#### Scenario: Replay after the exploration policy changes
- **WHEN** a saved history runs with the same execution identity and a different host selection policy
- **THEN** the worker consumes the recorded decisions without consulting that policy or injecting the expected events

#### Scenario: Invalid input
- **WHEN** a history exceeds its declared size or step limit, references an unknown action or uses an unsupported version
- **THEN** the runner rejects it before executing any application action and names the invalid field or limit

### Requirement: Exact replay verification
Exact verification SHALL require a matching build, replay revision, configuration, ordered semantic trace, verdicts and nonempty execution checksum. It SHALL distinguish an incompatible identity, missing evidence and a reproducibility failure from an application violation.

#### Scenario: Fresh and reused workers
- **WHEN** a fixed fixture runs 100 times including fresh workers and reused workers after other seeds
- **THEN** all 100 runs agree on the ordered trace, property outcomes and checksum for that fixture

#### Scenario: A worker loses its final event
- **WHEN** the runner receives incomplete output or reaches its watchdog deadline
- **THEN** it reports an incomplete run and never certifies an exact match

### Requirement: Shared prefix verification
Everett SHALL compare stable decision identifiers, chosen inputs, ordered observations, virtual times and available choices up to the intended fork. It SHALL identify the first mismatch and reject the sibling relationship on divergence.

#### Scenario: Different endings
- **WHEN** two runs with the same fixture and simulation seed agree through the decision boundary and then choose different actions
- **THEN** the runner accepts the shared prefix even if the final checksums differ

#### Scenario: Hidden drift
- **WHEN** the final state matches but the available actions differ at the second boundary before a fork
- **THEN** Everett reports that boundary as the first divergence and excludes the proposed branch

### Requirement: Replay on another build
Everett SHALL require an explicit regression mode to evaluate a saved scenario against a different build and SHALL assess current properties without requiring the previous checksum.

#### Scenario: Fixed build
- **WHEN** a corrected build executes the saved decisions and satisfies the previously violated property with its trigger exercised
- **THEN** regression mode reports the new result and preserves the original evidence while exact mode reports an incompatible build
