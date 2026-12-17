## ADDED Requirements

### Requirement: Durability across restart
Exact replay SHALL verify ordered node transitions. The integration example SHALL check an acknowledged write after restart.

#### Scenario: Lost write
- **WHEN** the example acknowledges a write lost on crash
- **THEN** exact replay reproduces the violation and regression replay exercises the same check successfully after syncing before acknowledgement
