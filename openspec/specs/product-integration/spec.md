# product-integration Specification

## Purpose

Let developers exercise an ordinary Go product in Everett using its public operations and observable dependency interactions.

## Requirements

### Requirement: Independent product source
The collector SHALL use the same product source for native execution and simulation. Its production dependency graph SHALL exclude Everett and GoSim libraries. Its API and implementation SHALL require no simulation-specific parameters, state, build variants or hooks.

#### Scenario: Run without the harness
- **WHEN** a developer builds and tests the collector in isolation with a normal Go toolchain and a simple peer
- **THEN** collection and synchronization work without installing Everett or GoSim

#### Scenario: Run under simulation
- **WHEN** the worker runs that same revision
- **THEN** the harness calls the same public operations with a controlled peer and no product source changes

### Requirement: External coordination
The harness SHALL expose the overlap through the peer's acknowledgment boundary and allow either completion order without reading or modifying private product state.

#### Scenario: Discover both orders
- **GIVEN** the peer has received A alone and withheld its acknowledgment
- **WHEN** exploration exhausts the two choices without a supplied failing history
- **THEN** it verifies a shared prefix and retains both collecting B before sync completes and completing sync before collecting B

#### Scenario: Stop at a held boundary
- **WHEN** a run ends with the peer withholding acknowledgment
- **THEN** teardown releases or cancels outstanding work within the configured bound without reporting a preservation violation

### Requirement: Observable preservation evidence
For a collector whose successful full sync uploads all pending records, the harness SHALL compare accepted records still unacknowledged after both actions with the uploads of a subsequent successful full sync. It SHALL use only public results and peer evidence and distinguish actual uploads from expected records.

#### Scenario: Lost record
- **GIVEN** B was accepted before the first sync finished and only A was acknowledged
- **WHEN** a successful follow-up full sync with complete peer evidence omits B
- **THEN** the report identifies B as missing and shows the acceptance, acknowledgment and follow-up evidence

#### Scenario: Preserved record
- **GIVEN** the first sync finished before B was accepted
- **WHEN** the successful follow-up sync uploads B
- **THEN** the preservation check is exercised and passes

#### Scenario: Incomplete evidence
- **WHEN** the follow-up sync fails, times out or lacks a complete peer observation
- **THEN** the run is incomplete and the check reports neither success nor a preservation violation

### Requirement: Product-only regression
The collector campaign SHALL support verification of the discovered failure and its correction with unchanged harness, peer behavior, property and recorded decisions.

#### Scenario: Replay across revisions
- **WHEN** the saved failing history runs in exact mode on the faulty build
- **THEN** the same trace, checksum and violation naming B reproduce
- **WHEN** only the product is corrected and the history runs in regression mode
- **THEN** the follow-up upload includes B, the exercised check passes and the original failure remains available
