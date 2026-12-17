# Spec Delta

## ADDED Requirements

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
