# Everett user manual

Everett explores the order in which operations complete, checks the resulting
behavior, and saves reproducible failures. The bundled command-line workflow
runs a synthetic collector under GoSim. The Go `scenario` package lets you
register actions and evaluate properties in your own tests.

1. [Build and run the demo](#build-and-run-the-demo)
2. [Explore a campaign](#explore-a-campaign)
3. [Inspect and replay a finding](#inspect-and-replay-a-finding)
4. [Use the Go SDK](#use-the-go-sdk)
5. [Run in CI](#run-in-ci)
6. [Limits and troubleshooting](#limits-and-troubleshooting)

## Build and run the demo

Start in the standalone collector example. Its walkthrough puts the fixture,
both completion orders, the expected results, and the runnable source
together. The quick run uses the Everett Go SDK and ordinary Go concurrency.
[Collector overlap example](../examples/collector/README.md)

```sh
cd examples/collector
GOTOOLCHAIN=go1.26.12 go run ./cmd/demo
```

For the full exploration and replay demo, use Linux amd64 with Git, Go, a C
compiler, a POSIX shell, and Python 3. Everett uses Go 1.26.12 and GoSim v0.9.2
with the runtime-only `rt` feature in `gosim.json`. The first run can download
the pinned toolchain and dependencies. Once the module cache is populated, the
worker builds and runs with `GOPROXY=off`.

Run the full demo from the example directory.

```sh
./run.sh
```

The demo exercises the following cases and saves the JSON reports under
`.gosim/demo/` at the checkout root.

| Report | Expected exit | What happened |
| --- | ---: | --- |
| `clean.json` | 0 | The preservation check ran and passed in both orders. |
| `faulty.json` | 1 | A repeatable preservation failure was found. |
| `incomplete.json` | 2 | The run budget expired with choices remaining. |
| `inspected.json` | 0 | The saved replay artifact decoded successfully. |
| `exact.json` | 1 | Exact replay reproduced the saved violation. |

The demo script itself succeeds when it observes all five expected outcomes.

### Build the CLI and worker separately

Run these commands from the checkout root.

```sh
export GOTOOLCHAIN=go1.26.12
go mod download all
export GOPROXY=off
go tool gosim build-tests ./internal/replay
go build -o .gosim/everett ./cmd/everett
```

Run `explore` and `replay` from the checkout root. Everett invokes a native
Go test driver against the prebuilt worker. Rebuild the worker after source or
configuration changes. Keep generated reports outside the checkout or under
`.gosim/` so they do not change GoSim’s input identity. OpenSpec is used to
review the project specs and archives.

## Explore a campaign

The collector prepares a batch containing record `A`. Another operation can
commit `B` before or after sync acknowledges `A`. In the fault-injected
fixture, completing sync clears the queue, which loses `B` if it was
committed before the acknowledgment. The named guarantee is
`preserve-unacknowledged-record`.

```sh
.gosim/everett explore
.gosim/everett explore --faulty --policy uniform --campaign-seed 7 --simulation-seed 108
.gosim/everett explore --runs 1
```

The exploration starts with no supplied failing history. It discovers the
enabled actions, runs alternate prefixes, and keeps a child history only
after verifying its shared prefix. The controller confirms a candidate
violation with two replays and compares their exact evidence. It then tries
bounded history reduction and retains the original evidence alongside the
shortest verified witness.

| Flag | Default | Use |
| --- | --- | --- |
| `--faulty` | `false` | Enable the synthetic queue-clearing fault. |
| `--policy` | `uniform` | Use uniform sampling or `guided` selection. Guided favors less-visited projected transitions, with periodic uniform picks. |
| `--campaign-seed` | `1` | Seed the host policy’s choices. Use a nonnegative integer. |
| `--simulation-seed` | `1` | Seed GoSim execution independently of the host policy. |
| `--runs` | `5` | Cap attempted worker runs, including frontier discovery. Must be positive. |
| `--depth` | `2` | Cap recorded decisions per history. Use `0` to discover only the initial frontier. |
| `--wall` | `5s` | Cap discovery time using a Go duration such as `500ms` or `5s`. Must be positive. |
| `--reduce-attempts` | `4` | Cap reduction candidates per finding. Use `0` to keep the original witness. |
| `--output` | `.gosim/findings` | Choose where to retain evidence and confirmed replay artifacts. |

The run and wall budgets apply to discovery. Confirmation, reduction,
worker preparation, and cleanup can add time and work after the campaign.
Check `campaign.exhaustive`, `campaign.stop`, and `campaign.remaining`
together. Exhaustion applies to the fixture’s supported frontier. Queue,
lifecycle, and concurrency coverage count observed projections and
transitions, while distinct histories can reach the same projected state.

### Read the JSON report and exit code

Everett writes a versioned JSON summary to standard output. Redirect output
to a file and keep the process exit code. Use the built binary in automation
so the shell receives Everett’s own exit status.

| Exit | Meaning |
| ---: | --- |
| 0 | Required checks were exercised and satisfied, or `inspect` decoded the artifact. |
| 1 | A property violation was confirmed during exploration or reproduced during replay. |
| 2 | The invocation or evidence was invalid, or the evaluation was incomplete. Read `error` and any campaign or finding details. |

The top-level fields include `version`, `command`, `result`, and `exit_code`.
Commands that evaluate checks report the required property names and any
available verdicts. In a valid exploration report, a confirmed violation
takes precedence over other incomplete exploration work. A new transition
can coexist with a passing property result.

Each finding includes a `signature`, the path to its `evidence` report, and
a `confirmed` flag. Confirmed findings also include an `artifact` path and a
`replay` argument array. A finding that diverges during confirmation retains
diagnostic evidence.

## Inspect and replay a finding

Use the replay artifact path from `findings[].artifact`. If you ran the demo,
this command extracts that path from its report.

```sh
artifact=$(python3 -c 'import json; print(json.load(open(".gosim/demo/faulty.json"))["findings"][0]["artifact"])')
.gosim/everett inspect "$artifact"
.gosim/everett replay --mode exact "$artifact"
```

`inspect` reads the artifact without a worker and can run outside the
checkout. Read `artifact.scenario.decisions` for the chosen actions and
`artifact.expected.records` for the observed boundaries, events, and final
queue. `artifact.identity` records the build, fixture, toolchain,
configuration, and seed. The `expected` section includes verdicts and the
execution checksum. The separate evidence report contains confirmation
runs and reduction attempts. Use the replay artifact as the input to
`inspect` or `replay`.

| Replay mode | Use | What Everett verifies |
| --- | --- | --- |
| `exact` | Reproduce a witness on its original build and configuration. | Same fixture, decisions, seed, build identity, semantic trace, property verdicts, and nonempty checksum. |
| `regression` | Verify the recorded decisions on a changed build. | Same test, fixture, seed, and decisions. The current execution must exercise previously violated checks and satisfy required properties for exit 0. |

When validating a fix, retain the original artifact and rebuild the worker
from the fixed checkout. Run regression mode against the original witness.

```sh
go tool gosim build-tests ./internal/replay
.gosim/everett replay --mode regression "$artifact"
```

The reviewed clean fixture is also available as a quick regression check.

```sh
.gosim/everett replay --mode regression docs/synthetic-regressions/overlap-clean.json
```

An exact replay of a known fault can succeed at reproducing the trace and
still exit 1 because the property is violated. Inspect the report when
replay exits 2. A changed build, a missing trigger, and trace divergence
have different implications for the next run.

## Use the Go SDK

Import `github.com/jalsol/everett/scenario` to build scenarios in Go tests.
Use `scenario.New("collector")` to create a runner and `Register` to install
named actions with a `Run` function and optional availability predicate.
Actions should honor their context. The SDK uses ordinary Go timers on the
host and virtual time inside a GoSim worker. The bundled CLI is wired to
Everett’s synthetic collector. Use the Go SDK directly for application-specific
actions and adapters.

### Coordinate concurrent actions

| Method | Use |
| --- | --- |
| `Start(name, argument)` | Start work asynchronously and keep its operation handle. IDs contain the machine, epoch, and operation number. |
| `Emit(name)` or `EmitFields(name, fields)` | Record passive progress. Fields are copied into the journal. |
| `EnableHolds(true)` and `Checkpoint(name)` | Pause participating work at an explicit checkpoint. Holds start disabled. |
| `Await(ctx, op, name, number)` | Wait for a one-based milestone occurrence. A late waiter can read an occurrence already recorded. |
| `Release(op, occurrence)` | Resume the exact held occurrence. Release fails for a stale or already released hold. |
| `Cancel(op)` and `Join(ctx, op)` | Request cancellation and obtain the terminal result. Check both the join error and `Result.Err`. |
| `Observe(...)` or `ObserveCoordinated(...)` | Capture the journal and optionally read snapshots. Use a coordinated reader for evidence spanning components. |
| `AdvanceTime(ctx, duration)` | Wait while background operations progress. |
| `Restart(ctx, mode, adapter)` | Invoke a device transition and start a fresh epoch. Graceful mode drains the current operations. Crash mode interrupts old handles immediately. |
| `SetWaitLimit(duration)` and `Teardown(ctx)` | Set the maximum subsequent wait and clean up pending holds and operations. The runner starts with a one-second wait limit. |

For example, start sync and await its batch checkpoint. Start and join the
collect action while sync is held. Release the exact batch occurrence, join
sync, and evaluate preservation against a coherent snapshot. Place holds
outside locks that concurrent actions need. Use a passive rerun to check
whether the hold affected the behavior.

### Declare evidence and properties

Snapshots include a component, a view name, a revision, and copied
values or records. Checks that read multiple views of one component need
matching revisions. An observation can carry snapshots across components
when the reader coordinates them. The journal records sequence, time,
operation identity, and explicit causal predecessors. Equal timestamps
carry no causal inference by themselves.

| Check | Declare | Interpretation |
| --- | --- | --- |
| `SafetyCheck` | Property name, optional trigger, required views, predicate | Evaluate a bound or invariant, such as maximum queue depth. |
| `ReachabilityCheck` | Property name and milestone | Check whether the milestone was observed. Pass an explicit completion flag to distinguish a finished campaign from an interrupted one. |
| `EventualCheck` | Trigger, completion, duration, optional eligibility transitions | Evaluate eligible windows. Events at the deadline are processed in journal order before expiry. |
| `HistoricalCheck` | Trigger, durable-commit milestone, acknowledgment milestone, membership view | Compare pending obligations to the observed records. Emit the record ID in the `record` field on commit and acknowledgment events. |

A property may be `satisfied`, `violation`, `unexercised`, or
`inconclusive`. Eventual windows can also close as `ineligible` if eligibility
ends before completion. `ErrDeadlock` means the runner detected a conflicting
hold. `ErrInconclusive` covers coordination or evidence that could not decide
the outcome. A crashed operation can report `ErrInterrupted` in its result.

Run the SDK examples and tests from the checkout root.

```sh
GOTOOLCHAIN=go1.26.12 go test ./scenario -run '^Example(Runner|SafetyCheck)$' -v
GOTOOLCHAIN=go1.26.12 go test -race ./scenario ./examples/collector
```

[Runnable SDK examples](../scenario/example_test.go) · [SDK guide](scenario-sdk.md)

## Run in CI

Run the same commands as the GitHub workflows from the checkout root.

```sh
./scripts/everett-ci.sh regression .gosim/ci-regressions
./scripts/everett-ci.sh discovery .gosim/ci-discovery
```

The regression workflow runs on pull requests and pushes to `main`. It
also runs Everett’s worker cancellation self-test, which checks that a
canceled request returns no artifact, the worker exits cleanly, and a
fresh worker can exactly replay the same scenario. The workflow then replays a reviewed clean history and a fault-injected control, expecting
exits 0 and 1 respectively. The scheduled or manually dispatched discovery
workflow runs both policies across three paired seeds and uploads JSON
summaries, replay artifacts, and confirmation evidence. For a downloaded
report, replace its original runner path with the location of the extracted
artifact.

[CI and corpus maintenance](exploration.md#ci-invocation) · [Reviewed synthetic corpus](synthetic-regressions/)

## Limits and troubleshooting

| Symptom | What to check |
| --- | --- |
| Missing prebuilt worker or worker identity mismatch | Run from the checkout root with the pinned toolchain. Rebuild the worker after source or configuration changes. |
| Module lookup disabled | Run `go mod download all` with network access before setting `GOPROXY=off`. Check for a stale exported `GOPROXY` on a fresh checkout. |
| Native test fails with a `runtime.newcoro` link error | Use `go test -ldflags=-checklinkname=0 ./internal/replay` for the native GoSim harness. |
| `wall-time-limit`, `run-limit`, or `depth-limit` | Read `campaign.remaining` and adjust the corresponding discovery budget. Preserve incomplete results when comparing campaign outcomes. |
| Exact replay reports an incompatible identity | Use the original build and recorded configuration for exact replay. Use regression mode when evaluating a fix on a changed build. |
| Property did not run or evidence is missing | Check the trigger, event fields, and required snapshot revisions. Use `inspect` to locate the last available boundary. |
| Invalid artifact or input too large | Use the replay artifact from the summary. The reader supports version 1 and caps replay artifacts at 512 KiB. |

The replay harness caps inputs at 128 decisions and 16 KiB of JSON.
The bundled overlap campaign has two decision steps. A worker run has a
one-second virtual deadline, a two-second native watchdog, and limits on
frame payload and captured log sizes. A campaign cutoff can leave worker
cleanup in progress briefly after discovery stops.

Everett’s evidence applies to the exercised histories and modeled runtime
behavior. Hardware timing, filesystem and network behavior, flash durability,
and fleet behavior need separate validation.

[Replay evidence and limitations](replay-experiment.md) · [Exploration benchmark](exploration.md#paired-baseline-and-guided-benchmark) · [OpenSpec behavior contracts](../openspec/specs/)
