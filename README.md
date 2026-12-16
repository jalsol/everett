# Everett

*One program. Many possible worlds.*

Everett is a Go testing tool for fuzzing an ordinary program's inputs and
deterministic simulated environment. It checks declared properties, saves
reproducible failures, and replays them exactly or against a fixed build. An
explicit action-order scenario facility remains available for workloads that
want Everett to choose the order of named actions.

**Status** — The Linux amd64 prototype includes replay, the overlap SDK,
bounded scenario discovery, and normal-program fuzzing. [Replay results and limitations](docs/replay-experiment.md)

[User manual](docs/user-manual.md) ·
[Checkout example](https://github.com/jalsol/everett-checkout-example)

## Fuzz a normal program

Write a normal top-level Go test that calls `scenario.RunWorkload`. The workload
keeps its own control flow and concurrency, declares its property catalog, and
requests fuzzed values where it uses them. Everett supplies the input tape and
simulation seed, runs a fresh GoSim worker for each candidate, and retains any
confirmed violation with a replay command.

The checkout example fuzzes a cart request sequence and an application-owned
asynchronous checkout with Everett's `everett fuzz` command. It includes the
GoSim tool dependency and `gosim.json` setup.

```sh
cd everett-checkout-example/harness
../.gosim/bin/everett fuzz --test TestCartRequests --seeds 1-3 --runs 10 --wall 60s --format text
```

The workload owns its operation order; Everett does not synthesize or reorder
application calls. Keep findings under `.gosim/` or outside the workload module
so generated files do not change GoSim's build identity. [Program fuzzing setup](docs/user-manual.md#fuzz-an-ordinary-go-program)

## Explicit action-order scenario demonstration

As a scenario facility, a collector prepares a batch containing record A. Another goroutine commits B while the batch is in flight. The peer acknowledges A. Does the collector still have B?

Everett can discover both completion orders from the available actions, show when B disappears, and save a short history that verifies the fix on the next build. Developers declare the guarantee. An observed state graph guides the next run. A familiar state alone cannot establish correctness.

## Implementation order

| Change | Question to answer | Review |
| --- | --- | --- |
| 1. [Prove GoSim replay](openspec/changes/archive/2026-12-16-prove-gosim-replay/proposal.md) | Can an unmodified worker reproduce a history and verify a shared prefix across different endings? | [Design](openspec/changes/archive/2026-12-16-prove-gosim-replay/design.md) · [Spec](openspec/specs/scenario-replay/spec.md) · [Tasks](openspec/changes/archive/2026-12-16-prove-gosim-replay/tasks.md) |
| 2. [Model overlapping actions](openspec/changes/archive/2026-12-16-model-overlapping-actions/proposal.md) | Can a small Go SDK coordinate concurrent work and distinguish a lost record from a stalled test? | [Design](openspec/changes/archive/2026-12-16-model-overlapping-actions/design.md) · [Actions](openspec/specs/async-scenarios/spec.md) · [Properties](openspec/specs/property-evaluation/spec.md) · [Tasks](openspec/changes/archive/2026-12-16-model-overlapping-actions/tasks.md) |
| 3. [Explore scenario branches](openspec/changes/archive/2026-12-16-explore-scenario-branches/proposal.md) | Can Everett discover the failure without a supplied failing script and retain it as a CI regression? | [Design](openspec/changes/archive/2026-12-16-explore-scenario-branches/design.md) · [Search](openspec/specs/scenario-exploration/spec.md) · [Regression](openspec/specs/regression-workflow/spec.md) · [Tasks](openspec/changes/archive/2026-12-16-explore-scenario-branches/tasks.md) |
| 4. [Fuzz normal programs](openspec/changes/fuzz-normal-programs/proposal.md) | Can an ordinary Go program be explored by fuzzing its inputs and environment without Everett choosing its operation order? | [Design](openspec/changes/fuzz-normal-programs/design.md) · [Tasks](openspec/changes/fuzz-normal-programs/tasks.md) |

All four changes have shipped in this prototype. The exploration benchmark compares guided selection with the uniform baseline under equal budgets. The fourth change adds normal-program fuzzing as the primary project path and keeps the action-order SDK as an explicit scenario facility.

Its specs cover:

1. [program-simulation](openspec/changes/fuzz-normal-programs/specs/program-simulation/spec.md) — run ordinary Go tests as simulated workloads.
2. [workload-fuzzing](openspec/changes/fuzz-normal-programs/specs/workload-fuzzing/spec.md) — represent inputs as fuzzer decisions, record guidance and search within bounded campaigns.
3. [environment-faults](openspec/changes/fuzz-normal-programs/specs/environment-faults/spec.md) — add deterministic fault profiles, fault pauses and custom hooks.
4. [property-evaluation](openspec/changes/fuzz-normal-programs/specs/property-evaluation/spec.md) — evaluate the assertion vocabulary and declared property catalog across a campaign.
5. [scenario-replay](openspec/changes/fuzz-normal-programs/specs/scenario-replay/spec.md) — store program runs and verify exact and regression replay.
6. [regression-workflow](openspec/changes/fuzz-normal-programs/specs/regression-workflow/spec.md) — expose program findings, replay commands and the CI result contract.

## Run the replay experiment

Use Linux amd64 with a C compiler for GoSim's SQLite build cache. The experiment uses Go 1.26.12, GoSim v0.9.2 (commit `64ac3b2a20806bb4f9470232e12fabdfd5d13852`), and the runtime-only `rt` feature in `gosim.json`. Run from the checkout root.

```sh
export GOTOOLCHAIN=go1.26.12
go version
go list -m github.com/neria-cloud/gosim
go mod download all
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

## Explore the collector scenario

This is the explicit action-order scenario facility. Use Everett's `explore`,
`inspect`, and `replay` commands to find and reproduce the collector failure.
[Collector quickstart](examples/collector/README.md)

Register a plan in a normal Go test with `scenario.RunTest` and use
`everett explore --test TestName` to try the action orders in your own project.
[Action-order setup](docs/user-manual.md#explore-an-action-order-scenario)

## Review the specs and archived plans

With OpenSpec installed, run these commands from the checkout.

```sh
openspec list --specs
openspec validate --specs --strict
```

The main specs describe Everett’s behavior. The archived plans record the implementation tasks. The simulator’s checks provide evidence for the histories exercised within its model. Hardware timing, physical flash durability and fleet behavior need separate validation.
