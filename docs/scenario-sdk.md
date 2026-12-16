# Scenario SDK

## Program workloads

A normal Go test enters Everett with `scenario.RunWorkload`. The workload
declares its property catalog before execution and then receives a
`*scenario.WorkloadContext`. Under plain `go test` the workload runs once with
local values; under `everett fuzz` Everett supplies recorded decisions.

```go
scenario.RunWorkload(t, scenario.Workload{
	Properties: []scenario.Property{
		{ID: "positive", Kind: scenario.Always},
		{ID: "saw-positive", Kind: scenario.Sometimes},
		{ID: "empty-cart", Kind: scenario.Unreachable},
	},
	Run: func(_ context.Context, ctx *scenario.WorkloadContext) error {
		value := ctx.Int(1, 10)
		ctx.Always("positive", value > 0)
		ctx.Sometimes("saw-positive", value > 5)
		if value == 0 {
			ctx.Unreachable("empty-cart", true)
		}
		return nil
	},
})
```

`WorkloadContext` also exposes `Choice`, `Bytes`, lifecycle markers
(`Event`, `SetupComplete`), declared coverage points (`Coverage`), guidance
(`GuidanceNumber`, `GuidanceBool`, `GuidanceJSON`) and fault pause/resume
(`PauseFaults`, `ResumeFaults`, `AddFaultHook`). Input requests consume one
recorded decision in order.

### Assertion vocabulary

Every assertion names a property ID and a condition. Each ID must appear in
the declared catalog with the same kind. Assertions record evidence and do not
terminate the workload.

| Kind | Satisfied when | Violation when |
| --- | --- | --- |
| `Always` | Every evaluation is true. | Any evaluation is false. |
| `AlwaysOrUnreachable` | Every evaluation that runs is true. | Any evaluation is false. |
| `Sometimes` | At least one evaluation is true. | Never satisfied; the campaign remains incomplete. |
| `Reachable` | At least one evaluation reports the site reached (`true`). | Never reached; the campaign remains incomplete. |
| `Unreachable` | A site is explicitly reported not reached (`false`). | An evaluation reports the site reached (`true`). |

Across a campaign, Always and AlwaysOrUnreachable fail if any run evaluates
them false. Sometimes and Reachable satisfy only after at least one satisfying
evaluation; a campaign that ends first leaves the property unexercised. A
reached Unreachable site fails the campaign. A budget cutoff can leave a
required property undecided, and that property remains incomplete rather than
satisfied.

### Catalog rules

Declare every property identity and kind before the run. Everett reports all
declared properties, including those never evaluated. Duplicate declarations or
the same ID with conflicting kinds invalidate a run or campaign before that
property contributes a verdict. A required property with no evaluation is
reported as unexercised, not satisfied.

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

With checkpoint holds enabled, the collector lost B only when B was
committed before the sync completed. The other ordering kept B. A fresh
worker exactly reproduced the failing trace at
simulation seed 1. The saved artifact retains the causal edge from the peer hold to its
release, the accepted record, and the completed follow-up sync that omitted B.

With the same decisions and seed, the passive rerun kept B and the
preservation check passed. For this run the failure depended on the
controlled hold. The test retains the full controlled trace for replay.
[Overlap replay test](../internal/replay/overlap_native_test.go)
