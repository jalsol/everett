## Context
GoSim counters cannot stop at selected calls. Everett owns a temporary module and already enumerates disk images after a crash.

## Goals / Non-Goals
Explore direct Go filesystem API calls without changing upstream, dependency sources or the application checkout. This does not intercept kernel operations, indirect calls or every concurrent interleaving.

## Decisions
Type-check local packages and wrap supported callees, retaining argument evaluation and return values. Use machine-local hooks and a surviving workload coordinator. Only nodes with recovery callbacks contribute events. Pause the calling goroutine until the coordinator allows it to continue or crashes the node. Cancel the workload driver on a selected point and require it to return before checking recovered data.

Spend one worker run on discovery and one per selected occurrence, in order, replaying the same seed and input prefix. Limit recorded sites per discovery and states per crash. Preserve the normal stop on confirmed violation. Record ordered site evidence and reject divergent prefixes. Exact replay compares source locations. Regression can move lines but must match node and operation order.

## Risks / Trade-offs
Instrumentation changes scheduling. Other goroutines may progress during the handoff. Require a cancellation-aware driver and a named workload with fs and no scheduled faults. Bound trace size and report truncation.

## Migration Plan
Opt in through CLI flags. Retain existing manual checks and optional evidence fields.
