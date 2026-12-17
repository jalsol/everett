# repository-exploration Specification

## Purpose

Explore a Go module without user-authored workloads and report exactly how each finding was reached.

## Requirements

### Requirement: Preview and select targets
Everett SHALL accept a Go package pattern for discover and fuzz, with stable identities for applications, ordinary tests and component functions. Discovery SHALL execute no target code.

#### Scenario: Preview a module
- **WHEN** a user runs `everett discover ./...` twice on unchanged sources
- **THEN** both lists show the same ordered targets and unsupported signatures with reasons, without running initializers

#### Scenario: Explicit workload
- **WHEN** a user supplies both a pattern and --test
- **THEN** Everett rejects the ambiguity and describes the two valid modes

### Requirement: Disposable preparation
Repository campaigns SHALL work without Everett imports, configuration or tests and preserve original sources, module metadata and configuration.

#### Scenario: Clean module
- **WHEN** a campaign finishes or is cancelled in a module without tests
- **THEN** no generated test, simulator configuration or module edits remain in the checkout

### Requirement: Best effort scheduling
Everett SHALL prioritize applications, continue independent targets after startup failure and share run and wall limits across the campaign.

#### Scenario: Missing database
- **WHEN** a server requires unavailable PostgreSQL and independent targets fit the budget
- **THEN** the report identifies blocked startup, runs ordinary Go tests with multiple seeds and exercises eligible functions with bounded inputs including zero

#### Scenario: Exhaustion
- **WHEN** the campaign reaches its limit
- **THEN** the report separates unattempted targets from completed, blocked, skipped and incomplete targets and identifies the reason for each gap

### Requirement: Attributable outcomes
Everett SHALL label findings by application, test or component origin and require two matching reruns of an attributable panic, runtime failure, runtime-reported deadlock or test failure. Timeouts, unexplained worker loss and harness faults SHALL remain incomplete.

#### Scenario: Direct function panic
- **WHEN** a generated zero divisor causes the same panic in both reruns
- **THEN** the report labels it a component finding without claiming application reachability and exits 1

#### Scenario: Ordinary test
- **WHEN** a schedule-dependent test assertion repeats twice under the original seed
- **THEN** the report names the test and labels the finding as test origin

#### Scenario: No confirmed findings
- **WHEN** a campaign finishes without a confirmed finding
- **THEN** it exits 2 if nothing ran or a selected runnable target was blocked or incomplete, otherwise 0, and lists gaps even on success

### Requirement: Replay generated findings
Everett SHALL print a replay command and preserve generated execution identity, concrete inputs and seed for each confirmed finding.

#### Scenario: Temporary workspace removed
- **WHEN** exact replay runs after cleanup
- **THEN** it reconstructs the original case on a matching build and rejects changed build identity before execution
