## ADDED Requirements

### Requirement: Replay explicit crash checkpoints
Replay SHALL regenerate crash states from the workload and seed without persisting simulator handles.

#### Scenario: Exact replay
- **WHEN** the ordered checkpoint summaries or state assertions change
- **THEN** exact replay rejects the mismatch

#### Scenario: Regression replay
- **WHEN** a fix changes the number of possible images
- **THEN** replay permits different counts but requires the same checkpoint targets and budgets and exercises the previously violated recovery property on every checked image
