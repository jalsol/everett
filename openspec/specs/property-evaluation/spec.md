# property-evaluation Specification

## Purpose

Combine observations across runs to distinguish violated properties from checks that never ran.

## Requirements

### Requirement: Assertion vocabulary
Each check SHALL record its stable ID and outcome without stopping execution. A true Unreachable check SHALL report a violation.

#### Scenario: Always fails without stopping the run
- **WHEN** an Always assertion evaluates false during a run
- **THEN** Everett records a violation for that property and the program continues its remaining work so later evidence can be collected

#### Scenario: Unreachable site is reached
- **WHEN** an Unreachable check reports true
- **THEN** Everett records a violation naming the site

### Requirement: Campaign assertion semantics
Always and AlwaysOrUnreachable SHALL fail on any false observation. Sometimes and Reachable SHALL require at least one true observation. Undecided required checks SHALL remain incomplete.

#### Scenario: Sometimes never satisfied
- **WHEN** a campaign ends normally and a required Sometimes condition never held in any run
- **THEN** Everett reports that property as unmet and the campaign as incomplete

#### Scenario: Always fails in one run
- **WHEN** one run in an otherwise passing campaign evaluates a required Always condition false
- **THEN** the campaign reports a violation even though other runs satisfied it

### Requirement: Enumerable property catalog
Workloads SHALL declare unique IDs and kinds up front. Everett SHALL reject conflicts and report every check, including skipped ones.

#### Scenario: Declaration never executed
- **WHEN** a declared property's assertion site is absent from every run in the campaign
- **THEN** the report lists the property as unevaluated and does not silently omit it

#### Scenario: Conflicting declaration
- **WHEN** the same property identity is declared with different kinds in one campaign
- **THEN** the campaign is rejected before the property can contribute a verdict
