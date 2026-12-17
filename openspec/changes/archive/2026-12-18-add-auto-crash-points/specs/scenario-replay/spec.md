## ADDED Requirements

### Requirement: Automatic point replay
Everett SHALL rebuild instrumentation for saved automatic findings, replay the target occurrence and verify the recorded recovery evidence.

#### Scenario: Exact recovery
- **WHEN** a saved automatic finding is replayed on the same build
- **THEN** operation sequence, selected occurrence, state evaluations and checksum must match

#### Scenario: Changed recovery
- **WHEN** the fixed build no longer reaches the selected node and operation sequence
- **THEN** regression replay reports incomplete evidence
