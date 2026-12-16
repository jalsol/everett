# Scenario SDK

The runner records application milestones and coordinates operations using
ordinary Go concurrency. GoSim supplies the virtual clock when the same code
runs inside a simulation worker.

| Command | Behavior |
| --- | --- |
| Start | Register a handle in the current epoch and launch an available action. |
| Await | Wait for the requested milestone occurrence, including occurrences already in the journal. |
| Release | Resume one enabled checkpoint using its exact occurrence. |
| Join | Read the terminal result or wait for completion. |
| Cancel | Request cancellation through the action's context. |
| Observe | Copy the evidence recorded through the current boundary. |
| AdvanceTime | Wait on the scenario clock while other work progresses. |
| Restart | Use the device adapter to restart gracefully or after a crash and open a new epoch. |

The example exercises all eight commands. [Runnable example](../scenario/example_test.go)

```sh
GOTOOLCHAIN=go1.26.12 go test ./scenario -run '^ExampleRunner$'
```

### Virtual deadlines

An eventual check opens a window on its declared trigger while eligible. The
clock is simulation time. At the deadline, apply the events at that virtual
instant in journal order, then expire any window still open. A completion at
the deadline satisfies a still-eligible window. If eligibility ends first,
the window closes as ineligible. A later eligible trigger opens a fresh
window. An observation ending before a pending deadline is inconclusive.

### Declare evidence and guarantees

Register each action with a name and a Go function. Add an availability
predicate when the operation needs a prerequisite. Use passive milestones
for progress and checkpoint holds for controlled overlap.

Declare a property by name, its trigger, the required component views, and
its expected outcome. A component view has a revision and copied values or
record IDs. Use a coordinated reader for views taken across components.
Historical checks use durable commit and exact peer-acknowledgment events to
interpret the observed record set. A required recovery milestone is evaluated
across the campaign.

This example uses a queue snapshot and prints all three conditional outcomes.
[Runnable property example](../scenario/example_test.go)

```sh
GOTOOLCHAIN=go1.26.12 go test ./scenario -run '^ExampleSafetyCheck$' -v
```

## Collector overlap result

With checkpoint holds enabled, the faulty collector lost B only when B was
committed before the sync completed. The other ordering and both clean
controls kept B. A fresh worker exactly reproduced the failing trace at
simulation seed 1. The saved artifact retained 22 records, including the
causal edge from batch preparation to release and the named preservation
violation.

With the same decisions and seed, the passive rerun kept B and the
preservation check passed. For this run the failure depended on the
controlled hold. The test retains the full controlled trace for replay.
[Overlap replay test](../internal/replay/overlap_native_test.go)
