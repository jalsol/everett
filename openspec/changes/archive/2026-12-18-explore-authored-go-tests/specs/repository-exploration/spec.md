## MODIFIED Requirements

### Requirement: Preview and select targets
Discovery and fuzzing SHALL select top-level Go tests including ordinary tests and scenario workloads by package pattern and optional exact test name. Discovery SHALL return stable package-qualified identities without running target code. Everett SHALL NOT generate application traffic or direct function calls.

#### Scenario: Preview a module
- **WHEN** a package contains an ordinary test, a workload test and an HTTP server
- **THEN** discover lists each test once without starting the server and fuzz selects those same tests

#### Scenario: Explicit workload
- **WHEN** two packages contain TestCheckout and the pattern selects both with --test TestCheckout
- **THEN** both matching tests are selected independently and unrelated tests are excluded

#### Scenario: Empty selection
- **WHEN** no matching tests exist
- **THEN** fuzz exits 2, explains that nothing ran and suggests adding a Go test or scenario workload

### Requirement: Disposable preparation
Everett SHALL run eligible ordinary tests without requiring SDK imports or project configuration and preserve original sources, module metadata and configuration for both test kinds.

#### Scenario: Clean module
- **WHEN** a campaign is cancelled during execution
- **THEN** temporary simulation preparation leaves no changes to project files

### Requirement: Best effort scheduling
Everett SHALL share run and wall limits across tests, vary simulation seeds for both kinds, mutate SDK-requested inputs within each workload and continue independent tests after a blocked target.

#### Scenario: Ordinary tests alone
- **WHEN** a single ordinary test runs with multiple seeds and sufficient budget
- **THEN** it runs under each selected seed with normal assertions, cleanup and skip behavior

#### Scenario: Mixed campaign
- **WHEN** an ordinary test and a workload requesting integers share a sufficient budget
- **THEN** both receive repeated executions and only the workload receives generated integer decisions

#### Scenario: Missing database
- **WHEN** a test is blocked by unavailable PostgreSQL and budget remains
- **THEN** Everett reports the block and continues independent tests

#### Scenario: Exhaustion
- **WHEN** one package cannot start or the budget expires
- **THEN** the report distinguishes blocked, incomplete, skipped, unattempted and completed tests and records reasons for gaps

### Requirement: Attributable outcomes
Everett SHALL identify findings by package and test and require two matching reruns for attributable panics, runtime failures, runtime-reported deadlocks, test failures or property violations. Timeouts, worker loss and harness faults SHALL remain incomplete.

#### Scenario: Direct function panic
- **WHEN** a function would panic on zero but no selected test calls it with zero
- **THEN** Everett makes no synthetic call and reports no finding for that input

#### Scenario: Ordinary test
- **WHEN** a test assertion or workload violation repeats on both confirmation runs
- **THEN** Everett reports the failing test and evidence and exits 1

#### Scenario: No confirmed findings
- **WHEN** no failure is confirmed
- **THEN** Everett exits 2 if nothing ran or selected runnable work was blocked or incomplete, otherwise 0

## REMOVED Requirements

### Requirement: Replay generated findings
**Reason**: Generated cases are retired.
**Migration**: Use the originating Everett version for historical generated cases.

## ADDED Requirements

### Requirement: Replay authored tests
Everett SHALL print a replay command and preserve test identity, build, simulation settings, seed and ordered decisions for confirmed findings under the program replay contract.

#### Scenario: Fresh workspace
- **WHEN** exact replay runs after temporary preparation has been removed
- **THEN** Everett reproduces the test on a matching build with recorded decisions, empty for ordinary tests, and rejects changed build identity before execution
