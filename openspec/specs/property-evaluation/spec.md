# property-evaluation Specification

## Purpose

Give developers an independent way to detect incorrect outcomes and distinguish them from missing or inconsistent observations.

## Requirements

### Requirement: Consistent observations
Everett SHALL evaluate checks using immutable events, coherent component snapshots or an explicitly coordinated snapshot. Each check SHALL declare its required evidence. An unavailable snapshot SHALL yield an inconclusive evaluation.

#### Scenario: Conflicting reads
- **WHEN** queue depth and record membership are from different revisions and the property requires a single revision
- **THEN** the evaluator reports insufficient evidence and records neither a pass nor a violation

### Requirement: Declared correctness
The SDK SHALL support safety, reachability, bounded eventual and historical preservation checks. Each verdict SHALL identify the property, trigger, evidence and observation boundary. Inferred behavior SHALL never redefine the expected result.

#### Scenario: Acknowledging one batch
- **GIVEN** the simulated peer acknowledged a batch containing A alone and B was committed after the batch was prepared
- **WHEN** sync finishes and the local queue omits B
- **THEN** the independent monitor reports a preservation violation naming B even if every prior run behaved that way

#### Scenario: Persistence through crash
- **WHEN** the collector reports a durable commit and the matching record is absent after recovery with no acknowledged delivery
- **THEN** the monitor reports the lost record using evidence captured before and after restart

#### Scenario: Resource budget
- **WHEN** observed outstanding work exceeds a declared queue bound at a coherent observation
- **THEN** the safety verdict includes both the observed value and the configured limit

### Requirement: Honest coverage and deadlines
A conditional property SHALL remain unexercised until its trigger occurs. Eventual checks SHALL use virtual deadlines and explicit eligibility conditions. A run cut short before an outstanding deadline SHALL be inconclusive. A required reachability goal SHALL be assessed across the declared campaign.

#### Scenario: No recovery
- **WHEN** a campaign ends normally without a required recovery milestone
- **THEN** Everett reports the reachability goal as unmet and related preservation checks as unexercised

#### Scenario: Eligible deadline expires
- **WHEN** connectivity remains available throughout a declared five-second virtual window and the required completion is still absent at the deadline
- **THEN** Everett records a liveness violation with the triggering event and elapsed virtual time

#### Scenario: Campaign interrupted
- **WHEN** the host budget expires before the completion window closes
- **THEN** the evaluation is inconclusive and cannot satisfy the required check
