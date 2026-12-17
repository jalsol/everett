# automatic-crash-points Specification

## Purpose
Exercise recovery at observed filesystem operations without editing the application or simulator.

## Requirements

### Requirement: Instrumented discovery
Everett SHALL instrument supported direct filesystem calls in prepared module sources only when requested and trace successful calls on recovery-enabled nodes in execution order.

#### Scenario: Typed selection
- **WHEN** the workload calls an os.File method and an unrelated method with the same name
- **THEN** only the filesystem call contributes an occurrence and normal return values are preserved

### Requirement: Bounded automatic exploration
Everett SHALL reuse discovery seed and input decisions for selected occurrences and check restored images through the target node's recovery callback.

#### Scenario: Multiple mutations
- **WHEN** two eligible operations occur and the budget covers discovery and both checks
- **THEN** each operation is targeted in its own run unless a failure stops the campaign

#### Scenario: Limits
- **WHEN** discovery or image enumeration reaches its configured bound with more outcomes available
- **THEN** the report distinguishes the bounded coverage from exhaustive exploration

#### Scenario: Missing target
- **WHEN** no eligible mutation is observed or the selected prefix diverges
- **THEN** the campaign cannot claim successful recovery
