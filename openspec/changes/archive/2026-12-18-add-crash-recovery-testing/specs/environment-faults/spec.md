## ADDED Requirements

### Requirement: Paired node outages
Everett SHALL pair a node or filesystem crash with a seeded timed restart and record node, generation, virtual time and transition including unexpected exits and errors.

#### Scenario: Paused outage
- **WHEN** injections pause after a paired crash
- **THEN** the restart still occurs on expiry and the new generation is observable

#### Scenario: Missing recovery
- **WHEN** restart fails or the workload ends during the outage
- **THEN** the run cannot pass

#### Scenario: Node error
- **WHEN** a node returns an error during a run
- **THEN** the report identifies the node and error and the run cannot pass
