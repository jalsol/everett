# Spec Delta

## ADDED Requirements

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
