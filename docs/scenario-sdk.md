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

## Input decisions

`Int`, `Choice` and `Bytes` consume one recorded decision in order. Under
`everett fuzz` Everett may generate the missing tail from the input seed and
records every consumed decision. Replay uses the recorded tape strictly;
exhausting it or consuming a different request kind makes the run incomplete
rather than silently changing the input history. A search campaign requests
fresh bootstrap tapes from independent input seeds while it has no novelty
evidence, and keeps using recorded tapes when it mutates a corpus parent.

## Fault controls

`PauseFaults` and `ResumeFaults` stop and restart new environment injections
around a check. Active faults remain recorded during a pause. `AddFaultHook`
registers a Go hook invoked at seeded points by a `hook` fault class; a hook
that returns an error or panics makes the run incomplete. [Fault profile and
class reference](user-manual.md#environment-faults)
