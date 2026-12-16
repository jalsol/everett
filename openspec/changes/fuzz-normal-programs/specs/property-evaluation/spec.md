# Spec Delta

## ADDED Requirements

### Requirement: Assertion vocabulary
The SDK SHALL provide Always, AlwaysOrUnreachable, Sometimes, Reachable and Unreachable assertions. Each SHALL use a stable message as its property identity. An assertion SHALL record its outcome without terminating the program, and a false condition SHALL produce a violation carrying the property identity and evaluation evidence.

#### Scenario: Always fails without stopping the run
- **WHEN** an Always assertion evaluates false during a run
- **THEN** Everett records a violation for that property and the program continues its remaining work so later evidence can be collected

#### Scenario: Unreachable site is reached
- **WHEN** an Unreachable assertion is evaluated during a run
- **THEN** Everett records a violation naming the site

### Requirement: Campaign assertion semantics
Property outcomes SHALL aggregate across all runs in a campaign. Always and AlwaysOrUnreachable SHALL fail if any evaluation is false. Sometimes and Reachable SHALL succeed only after at least one satisfying evaluation. A campaign that ends before a required condition can be decided SHALL remain incomplete rather than satisfied.

#### Scenario: Sometimes never satisfied
- **WHEN** a campaign ends normally and a required Sometimes condition never held in any run
- **THEN** Everett reports that property as unmet and the campaign as incomplete

#### Scenario: Always fails in one run
- **WHEN** one run in an otherwise passing campaign evaluates a required Always condition false
- **THEN** the campaign reports a violation even though other runs satisfied it

### Requirement: Enumerable property catalog
Every property identity SHALL be declared before execution. Everett SHALL report every declared property, including properties that were never evaluated. A required property with no evaluation SHALL remain unexercised and SHALL NOT count as satisfied. Duplicate or conflicting declarations SHALL invalidate the run.

#### Scenario: Declaration never executed
- **WHEN** a declared property's assertion site is absent from every run in the campaign
- **THEN** the report lists the property as unevaluated and does not silently omit it

#### Scenario: Conflicting declaration
- **WHEN** the same property identity is declared with different kinds in one campaign
- **THEN** the campaign is rejected before the property can contribute a verdict
