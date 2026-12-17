# Design
## Context
Independent one-shot actions cannot enforce ordering. The controller already expires timed faults before checking pauses.
## Goals / Non-Goals
Make recovery reproducible and observable. Leave application readiness to workload assertions and defer exhaustive disk enumeration.
## Decisions
Use one timed pair per class and target with the existing seeded bounds. Keep observations outside the node and distinguish generation changes from readiness. Exercise disk recovery with a single key and separate acknowledgement and read signals.
## Risks / Trade-offs
A run can finish during downtime. Treat that as incomplete. Avoid stale contexts by creating one per boot. A missing post-restart read must never pass.
## Migration Plan
Keep independent actions and add optional evidence to findings.
