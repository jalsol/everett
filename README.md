# Everett

*One program. Many possible worlds.*

Everett is a proposed Go testing tool for exploring how overlapping operations affect application correctness. The first target is an offline collector that can run on a laptop with synthetic data.

**Status** — The Linux amd64 GoSim replay experiment passed the SDK gate. [Replay results and limitations](docs/replay-experiment.md)

## First demonstration

A collector prepares a batch containing record A. Another goroutine commits B while the batch is in flight. The peer acknowledges A. Does the collector still have B?

Everett should discover both completion orders from the available actions, show when B disappears, and save a short history that verifies the fix on the next build. Developers declare the guarantee. An observed state graph guides the next run. A familiar state alone cannot establish correctness.

## Implementation order

| Change | Question to answer | Review |
| --- | --- | --- |
| 1. [Prove GoSim replay](openspec/changes/prove-gosim-replay/proposal.md) | Can an unmodified worker reproduce a history and verify a shared prefix across different endings? | [Design](openspec/changes/prove-gosim-replay/design.md) · [Spec](openspec/changes/prove-gosim-replay/specs/scenario-replay/spec.md) · [Tasks](openspec/changes/prove-gosim-replay/tasks.md) |
| 2. [Model overlapping actions](openspec/changes/model-overlapping-actions/proposal.md) | Can a small Go SDK coordinate concurrent work and distinguish a lost record from a stalled test? | [Design](openspec/changes/model-overlapping-actions/design.md) · [Actions](openspec/changes/model-overlapping-actions/specs/async-scenarios/spec.md) · [Properties](openspec/changes/model-overlapping-actions/specs/property-evaluation/spec.md) · [Tasks](openspec/changes/model-overlapping-actions/tasks.md) |
| 3. [Explore scenario branches](openspec/changes/explore-scenario-branches/proposal.md) | Can Everett discover the failure without a supplied failing script and retain it as a CI regression? | [Design](openspec/changes/explore-scenario-branches/design.md) · [Search](openspec/changes/explore-scenario-branches/specs/scenario-exploration/spec.md) · [Regression](openspec/changes/explore-scenario-branches/specs/regression-workflow/spec.md) · [Tasks](openspec/changes/explore-scenario-branches/tasks.md) |

The replay experiment and overlapping-actions SDK are complete. The next change explores scenario branches. Keep coverage-guided search accountable to a random baseline under equal budgets.

## Run the replay experiment

Use Linux amd64 with a C compiler for GoSim's SQLite build cache. The experiment uses Go 1.26.12, GoSim v0.9.2 (commit `64ac3b2a20806bb4f9470232e12fabdfd5d13852`), and the runtime-only `rt` feature in `gosim.json`. Run from the checkout root.

```sh
export GOTOOLCHAIN=go1.26.12
go version
go list -m github.com/neria-cloud/gosim
go mod download
GOPROXY=off go tool gosim build-tests ./internal/replay
GOPROXY=off go test -ldflags=-checklinkname=0 ./internal/replay
```

The first commands can download the pinned toolchain and dependencies. The build and native test use the local module cache. The linker flag allows GoSim's runtime linknames in the native test driver. Set `GOTOOLCHAIN` in the shell running these commands to select the compiler for this experiment.

Replay inputs allow up to 128 decisions and 16 KiB of JSON. The worker has
a one-second virtual deadline and a 128 KiB budget for replay frame payloads.
The native adapter rejects captured logs above 512 KiB and starts closing a
worker after two wall-clock seconds per run. GoSim's close can wait up to five
more seconds before killing the process. A timed-out or invalid run is
incomplete, and the next run starts a fresh worker.

## Explore the collector

Run `./scripts/everett-demo.sh` on Linux amd64 to discover the synthetic
collector failure, inspect the saved evidence, and replay it.
[Demo, benchmark, and CI commands](docs/exploration.md)

## Review the plans

With OpenSpec installed, run these commands from the checkout.

```sh
openspec list
openspec status --all
openspec validate --all --strict
```

OpenSpec tracks the remaining implementation tasks. Passing the simulator's checks will provide evidence for the histories exercised within its model. Hardware timing, physical flash durability and fleet behavior need separate validation.
