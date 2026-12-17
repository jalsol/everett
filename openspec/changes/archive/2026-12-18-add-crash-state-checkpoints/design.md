## Context
A GoSim crash iterator and its snapshots belong to one simulation. An independent recovery machine can restore each image.

## Goals / Non-Goals
Support explicit workload checkpoints and bounded replay. Leave automatic checkpoint placement and distributed snapshotting out of scope.

## Decisions
Consume the source node at a checkpoint. Require fs, a positive limit, and no scheduled fault classes. Serialize checkpoints and reject nesting. Run the callback on a fresh machine for each image, closing the machine, snapshot and iterator on all normal and error paths. Keep application assertions in the workload and distinguish callback errors from violations.

Record ordered checkpoint summaries and tag recovery assertions with checkpoint and state numbers. A limit reports partial coverage and retains violations. Exact replay compares evidence and checksum after regenerating states. Regression requires the same checkpoint targets and budgets and checks the prior failing property on the new outcomes, whose number may change.

## Risks / Trade-offs
Captured values are shared across machines. Document this and test filesystem isolation. Wall and virtual time limits still apply. A bounded pass describes only the checked states.

## Migration Plan
Use optional evidence fields so older runs keep their checksums.
