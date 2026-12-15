# Everett

*One program. Many possible worlds.*

Everett is a proposed Go testing tool for exploring how overlapping operations affect application correctness. The first target is an offline collector that can run on a laptop with synthetic data.

**Status** — Planning only. The GoSim backend and replay guarantees still need experimental verification.

## First demonstration

A collector prepares a batch containing record A. Another goroutine commits B while the batch is in flight. The peer acknowledges A. Does the collector still have B?

Everett should discover both completion orders from the available actions, show when B disappears, and save a short history that verifies the fix on the next build. Developers declare the guarantee. An observed state graph guides the next run. A familiar state alone cannot establish correctness.

## Implementation order

| Change | Question to answer | Review |
| --- | --- | --- |
| 1. [Prove GoSim replay](openspec/changes/prove-gosim-replay/proposal.md) | Can an unmodified worker reproduce a history and verify a shared prefix across different endings? | [Design](openspec/changes/prove-gosim-replay/design.md) · [Spec](openspec/changes/prove-gosim-replay/specs/scenario-replay/spec.md) · [Tasks](openspec/changes/prove-gosim-replay/tasks.md) |
| 2. [Model overlapping actions](openspec/changes/model-overlapping-actions/proposal.md) | Can a small Go SDK coordinate concurrent work and distinguish a lost record from a stalled test? | [Design](openspec/changes/model-overlapping-actions/design.md) · [Actions](openspec/changes/model-overlapping-actions/specs/async-scenarios/spec.md) · [Properties](openspec/changes/model-overlapping-actions/specs/property-evaluation/spec.md) · [Tasks](openspec/changes/model-overlapping-actions/tasks.md) |
| 3. [Explore scenario branches](openspec/changes/explore-scenario-branches/proposal.md) | Can Everett discover the failure without a supplied failing script and retain it as a CI regression? | [Design](openspec/changes/explore-scenario-branches/design.md) · [Search](openspec/changes/explore-scenario-branches/specs/scenario-exploration/spec.md) · [Regression](openspec/changes/explore-scenario-branches/specs/regression-workflow/spec.md) · [Tasks](openspec/changes/explore-scenario-branches/tasks.md) |

Start with the replay experiment. Proceed to the SDK once the repeatability matrix passes. Keep coverage-guided search accountable to a random baseline under equal budgets.

## Review the plans

With OpenSpec installed, run these commands from the checkout.

```sh
openspec list
openspec status --all
openspec validate --all --strict
```

The specs are proposed changes. Implementation tasks remain open. Passing the simulator's checks will provide evidence for the histories exercised within its model. Hardware timing, physical flash durability and fleet behavior need separate validation.
