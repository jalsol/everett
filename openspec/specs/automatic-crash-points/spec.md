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

### Requirement: Dependency selection
Everett SHALL accept a comma-separated list of exact external module paths through `--crash-deps` with `--crash-points auto`. It SHALL include reachable packages of those modules alongside local sources and leave other dependencies uninstrumented.

#### Scenario: Default scope
- **WHEN** only external code performs supported mutations and the option is absent
- **THEN** discovery reports no supported mutations

#### Scenario: Transitive selection
- **WHEN** an unselected wrapper calls a selected transitive storage module
- **THEN** the storage module contributes eligible occurrences and the wrapper contributes none

#### Scenario: Invalid scope
- **WHEN** the list is malformed, a module is unreachable or reserved for Everett or GoSim, or automatic mode is absent
- **THEN** Everett rejects the request with a diagnostic identifying the invalid option or module

### Requirement: Isolated dependency discovery
Everett SHALL instrument supported direct calls only in private prepared sources using unmodified GoSim. It SHALL preserve original sources and module cache contents and apply existing recovery eligibility, ordering and budgets across all selected sources.

#### Scenario: Dependency-only workload
- **WHEN** a recovery node successfully calls Write, Sync and Rename in order inside a selected module with sufficient budget
- **THEN** discovery records three module-qualified sites in order and targets each in a separate run unless a confirmed violation stops exploration

#### Scenario: Unsafe or unresolved copy
- **WHEN** a selected source escapes the prepared copy or cannot be resolved there
- **THEN** preparation fails before execution and identifies the affected module
