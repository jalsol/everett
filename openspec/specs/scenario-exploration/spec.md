# scenario-exploration Specification

## Purpose

Discover alternative orderings of legal actions automatically and preserve the evidence for each observed behavior.

## Requirements

### Requirement: Decision discovery
The explorer SHALL support exact histories, stopping at the next undecided boundary to list choices, and continuing a known prefix with a bounded generated suffix. It SHALL record concrete decisions and keep campaign choices separate from the simulation seed.

#### Scenario: Find the overlap without a script
- **GIVEN** the synthetic collector has A queued, one opportunity to collect B and one sync with a batch-prepared checkpoint
- **WHEN** a campaign covers the finite choices for completing sync before or after B commits without a supplied failing history
- **THEN** it retains both orders under the verified common prefix and identifies the preservation violation only when B commits before sync finishes

#### Scenario: Invalid continuation
- **WHEN** a recorded continuation requires an action absent from the current supported choices
- **THEN** the explorer stops that history and records the first unavailable decision without substituting another action

### Requirement: Coverage across projections
Everett SHALL track states, transitions and property encounters across declared projections including operation phases. Coverage SHALL exclude incidental identifiers and unbounded timestamps. A shared abstract state SHALL not establish equivalence between histories.

#### Scenario: Hidden history
- **WHEN** two histories reach the same queue bucket through different transitions
- **THEN** the report counts one projected queue state and both incoming transitions and retains evidence for both paths

#### Scenario: Different concurrency
- **WHEN** queue contents match but only one execution has a held sync
- **THEN** the concurrency projection distinguishes those observations even when the queue projection agrees

### Requirement: Bounded search
Everett SHALL offer random and coverage-guided selection with reproducible tie breaking, configurable limits on runs, depth and elapsed host time, and counts of remaining choices. Guided selection SHALL give priority to underexplored transitions while retaining opportunities to sample other histories.

#### Scenario: Fixed work budget
- **WHEN** two sequential campaigns use identical inputs, seeds and run and depth limits without hitting the host deadline
- **THEN** they produce the same sequence of choices and coverage totals for the same build

#### Scenario: Budget exhausted
- **WHEN** the run budget is reached with unexplored branches
- **THEN** the campaign stops and reports the remaining frontier, elapsed cost and exercised properties without claiming complete coverage
