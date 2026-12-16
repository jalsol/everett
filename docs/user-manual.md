# Everett user manual

Everett fuzzes an ordinary Go program's inputs and environment under a
deterministic simulator, checks declared properties, and saves reproducible
failures. The primary project path is a normal top-level Go test that calls
`scenario.RunWorkload` and runs with `everett fuzz`. Everett also keeps an
explicit action-order scenario facility: register actions with
`scenario.RunTest`, let `everett explore` choose their order, and use the
bundled collector as a worked example.

1. [Build Everett](#build-everett)
2. [Fuzz an ordinary Go program](#fuzz-an-ordinary-go-program)
3. [Inspect and replay a program finding](#inspect-and-replay-a-program-finding)
4. [Program CI result contract](#program-ci-result-contract)
5. [Explore the collector scenario](#explore-the-collector-scenario)
6. [Inspect and replay a scenario finding](#inspect-and-replay-a-scenario-finding)
7. [Explore an action-order scenario](#explore-an-action-order-scenario)
8. [Use the scenario SDK](#use-the-scenario-sdk)
9. [Run in CI](#run-in-ci)
10. [Limits and troubleshooting](#limits-and-troubleshooting)

## Build Everett

Use Linux amd64 with Git, Go, and a C compiler. Everett uses Go 1.26.12 and
GoSim v0.9.2 with the runtime-only `rt` feature in `gosim.json`.
The first run can download the pinned toolchain and dependencies. Once the
module cache is populated, the worker builds and runs with `GOPROXY=off`.
[Checkout example](https://github.com/jalsol/everett-checkout-example) ·
[Collector scenario quickstart](../examples/collector/README.md)

Run these commands from the checkout root to build the current CLI.

```sh
GOTOOLCHAIN=go1.26.12 go build -o .gosim/everett ./cmd/everett
```

For a normal program in another module, install the CLI at the same pinned
version as the SDK; the checkout example shows the complete module setup.
The bundled collector's scenario `explore` and `replay` commands run from the
Everett checkout root. Collector exploration builds the GoSim worker when it is
missing or stale, before the campaign timer starts. Collector replay uses
the worker for the current checkout. A prior `explore` or
`GOTOOLCHAIN=go1.26.12 go tool gosim build-tests ./internal/replay` prepares it.
Keep generated reports outside the checkout or under `.gosim/` so they do
not change GoSim's input identity.

## Fuzz an ordinary Go program

Everett can run a normal top-level Go test as a simulated workload. The test
keeps its own control flow and concurrency; Everett chooses only its inputs and
environment. A workload calls `scenario.RunWorkload`, declares its property
catalog and requests input values where it uses them.

Set up the workload module with GoSim. Run these commands from the module
root; the first command records GoSim's tool dependencies so the worker build
can find them.

```sh
go get github.com/neria-cloud/gosim@v0.9.2
go get -tool github.com/neria-cloud/gosim/cmd/gosim@v0.9.2
go get github.com/jalsol/everett/scenario@v0.1.1-0.20261216180142-c7360108954a
```

Add `gosim.json` next to the module's `go.mod`:

```json
{"schema": 2, "features": ["rt"], "simulation_os": "linux"}
```

The feature list is part of the worker identity. `rt` is required; add `fs`
and `net` only when the workload uses simulated filesystems or networks.

Place the workload in a top-level test:

```go
func TestCharge(t *testing.T) {
	scenario.RunWorkload(t, scenario.Workload{
		Properties: []scenario.Property{{ID: "charged", Kind: scenario.Always}},
		Run: func(_ context.Context, ctx *scenario.WorkloadContext) error {
			cart := NewCart(100)
			cart.ApplyDiscount(ctx.Int(1, 50))
			cart.Checkout()
			ctx.Always("charged", cart.Charged() == cart.Total())
			return nil
		},
	})
}
```

Plain `go test` runs the workload once with local values. Under Everett,
`everett fuzz` builds the GoSim worker, runs one fresh simulated process per
candidate and records the input decisions and evidence.

```sh
everett fuzz --test TestCharge --seeds 1-3 --runs 10 --wall 30s --format text
```

| Flag | Default | Use |
| --- | --- | --- |
| `--test` |  | Select one top-level Go test registered with `scenario.RunWorkload`. |
| `--package` | `.` | Select the package containing the test. |
| `--seeds` | `1` | Simulation seeds or ranges separated by commas, such as `1-5,9`. |
| `--runs` | `5` | Cap worker runs. |
| `--wall` | `5s` | Cap campaign wall time. |
| `--campaign-seed` | `1` | Seed host search choices and, by default, input decisions. |
| `--input-seed` | `0` | Override the independent input-decision seed. |
| `--policy` | `guided` | Use `guided` or `uniform` run selection. |
| `--format` | `json` | Use `text` for a short report or `trace` for detailed output. |
| `--output` | `.gosim/findings` | Choose where retained findings are stored. |

The worker module must declare GoSim's tool dependency and configuration.
Everett reports a setup error naming the missing `go.mod` tool statement or
`gosim.json` field before it executes the workload. The product package itself
does not need Everett or GoSim imports; only the test harness calls the SDK.

### Environment faults

Pass `--fault-profile profile.json` to `everett fuzz` to enable deterministic
environment faults. A profile is versioned and lists only the classes to
enable; a class that is absent or disabled is never injected.

```json
{
  "version": 1,
  "allow_overlap": false,
  "classes": [
    {"class": "network-partition", "targets": ["10.0.0.1->10.0.0.2"], "rate": 0.2, "min_duration_ns": 1000000, "max_duration_ns": 5000000},
    {"class": "node-crash", "targets": ["server"]},
    {"class": "hook", "rate": 0.5, "targets": ["custom"]}
  ]
}
```

`rate` is the probability of an injection at each seeded virtual-time slot;
`min_duration_ns` and `max_duration_ns` bound timed faults. `allow_overlap`
controls whether a timed fault may start while another is active. Network
faults name a directed link as `from->to` IPv4 addresses. Node and filesystem
faults name a workload machine declared in `Workload.Nodes`; declare a stable
IPv4 address on the node when network peers need to address it.

| Class | Effect | Required GoSim feature |
| --- | --- | --- |
| `network-delay` | Sets link latency bounds (`min_latency_ns`, `max_latency_ns`, `lambda`). | `net` |
| `network-loss` | Sets link fail and repair probabilities (`fail_probability`, `repair_probability`). | `net` |
| `network-partition` | Partitions a link for a bounded interval. | `net` |
| `node-stop` | Stops a declared machine. | `rt` |
| `node-crash` | Crashes a declared machine. | `rt` |
| `node-restart` | Restarts a declared machine. | `rt` |
| `filesystem-crash` | Applies the pending-state crash mode and crashes the target machine. | `fs` |
| `filesystem-read-only` | Makes a declared machine's filesystem read-only for a bounded interval. | `fs` |
| `filesystem-sync` | Introduces sync failure probabilities (`fail_probability`, `repair_probability`). | `fs` |
| `hook` | Invokes user hooks registered with `AddFaultHook`. | `rt` |

Fault timing and selection derive from the simulation seed and profile digest.
The report records the resolved profile and each injection's class, target and
virtual interval. Identical seed, profile and program produce the same fault
history. The profile is validated against the worker's `gosim.json` features
before execution; an unknown class or a class that needs a disabled `net` or
`fs` feature is rejected and named in the error. Node and filesystem faults
also require a declared machine target.

A workload can pause and resume injection around a consistency check:

```go
ctx.PauseFaults()
checkConsistency()
ctx.ResumeFaults()
```

Pausing stops new injections; already active faults keep running and are
reported as active in the pause evidence. A hook that returns an error or
panics makes the run incomplete rather than turning the hook failure into a
property violation.

### Inspect and replay a program finding

A confirmed program violation is retained under the campaign output directory
with a JSON artifact and a separate evidence report. The evidence report keeps
the discovery run, both confirmation reruns and any diagnostic detail.

```sh
artifact='/path/from/the/fuzz/report'
.gosim/everett inspect "$artifact"
.gosim/everett replay --mode exact "$artifact"
.gosim/everett replay --mode regression "$artifact"
```

`inspect` reads the artifact without starting the workload. `artifact.program`
contains the test, simulation seed, input decisions, resolved fault profile and
injections, property catalog and verdicts, lifecycle events, coverage points,
guidance, pause evidence and execution checksum. `artifact.identity` contains
the test, build digest, toolchain, target, enabled simulator features, fixture
digest, seed and trace revision.

| Mode | What must match | What it does |
| --- | --- | --- |
| `exact` | Build identity, simulator features, test, seed, input decisions, fault profile and injections, ordered evidence, verdicts and checksum. | Reproduces the recorded violation. A changed build or divergent run exits 2. |
| `regression` | Test, seed, input decisions, property catalog and fault profile. | Allows a changed build and assesses the current properties. The previously violated property must still be exercised. |

A timeout, missing final response frame, truncated artifact or mismatched run
is an incomplete result and never certifies success. Keep generated findings
under `.gosim/` or outside the workload module: GoSim's build identity hashes
local module contents, while `.gosim/` is excluded.

### Program CI result contract

Run `everett fuzz` from the workload module in CI and use its process exit code.
Use `--format json` for the versioned summary and check `findings[].replay` for
the local replay command.

| Exit | Meaning |
| ---: | --- |
| 0 | Every required declared property was satisfied; additional coverage did not fail the run. |
| 1 | A property violation was confirmed by two exact reruns and its artifact was retained. |
| 2 | The invocation was invalid, a required property was unexercised, or a run was truncated or incomplete. |

An unexercised required property is reported by name in `error` and in the
property verdicts, including a `Sometimes` or `Reachable` property that never
held. A campaign that stops at its run or wall budget still reports remaining
work in `program.remaining` and marks itself non-exhaustive, while satisfying
all required properties still exits 0.

## Explore the collector scenario

This is Everett's explicit action-order scenario facility. It chooses the order of declared actions; for an ordinary program whose own code owns control flow, use `everett fuzz` above.

The collector offers a batch containing record `A`. The harness holds the
peer's acknowledgment while discovery chooses whether to collect `B` or
finish the first sync. Once both choices complete, a full follow-up sync
checks whether the peer receives `B`. The baseline clears its queue after
the first acknowledgment, so it omits `B` when collection came first.
The guarantee is `preserve-unacknowledged-record`.

```sh
.gosim/everett explore --scenario collector --format text
.gosim/everett explore --scenario collector --format trace
.gosim/everett explore --policy uniform --campaign-seed 7 --simulation-seed 108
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
| `--scenario` | `collector` | Select the bundled collector scenario, which exercises the package in `examples/collector/product`. |
| `--test` |  | Select a top-level Go test registered with `scenario.RunTest` in your own project. |
| `--package` | `.` | Package containing the test selected by `--test`. |
| `--format` | `json` | Use `text` for the failing order and observed outcome, or `trace` for the full recorded timeline, including decision boundaries. |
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
together. Exhaustion applies to the scenario’s supported frontier. The
`uploads` projection buckets the number of records observed by the peer in
the first upload or the completed follow-up sync. A completed empty window
has size zero. An unavailable observation has size `unknown`. Lifecycle and
concurrency coverage count operation phases and active and held operations.

### Read the JSON report and exit code

Everett writes a versioned JSON summary to standard output by default. Use
`--format json` in automation if you want to specify the format explicitly.
All formats use the same exit codes. Use the built binary in automation so
the shell receives Everett's own exit status.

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

`campaign.histories` reports the visited decisions and their outcomes.
Sibling histories carry matching `verified_prefix` digests when they
verify against the same parent boundary.

Each finding includes a `signature`, the path to its `evidence` report, and
a `confirmed` flag. Confirmed findings also include an `artifact` path and a
`replay` argument array. A finding that diverges during confirmation retains
diagnostic evidence.

## Inspect and replay a scenario finding

Copy the artifact path from the replay command in the text output or from a
confirmed entry in the JSON `findings` array. Use that path in both commands.

```sh
artifact='/path/from/the/explore/report'
.gosim/everett inspect "$artifact"
.gosim/everett replay --mode exact "$artifact"
```

`inspect` reads the artifact without a worker and can run outside the
checkout. Read `artifact.scenario.decisions` for the chosen actions and
`artifact.expected.records` for boundaries, public operation outcomes, and
peer events. The `peer_evidence` summary lists accepted IDs, the first
upload and acknowledgment, and the IDs still owed at the start of the
follow-up. `follow_up_uploads` lists what the peer actually received. An
empty array means the full sync succeeded with zero uploads. A null value
means the observation did not complete. For the failing history, `B` is
expected, the observed list is empty, and the verdict names `B` in
`affected`. `artifact.identity` records the build, fixture, toolchain,
configuration, seed, and trace revision. Earlier queue-based artifacts remain
inspectable and carry their original evidence. The `expected` section includes verdicts and the
execution checksum. The separate evidence report contains confirmation
runs and reduction attempts. Use the replay artifact as the input to
`inspect` or `replay`.

| Replay mode | Use | What Everett verifies |
| --- | --- | --- |
| `exact` | Reproduce a witness on its original build and configuration. | Same fixture, decisions, seed, build identity, semantic trace, property verdicts, and nonempty checksum. |
| `regression` | Verify the recorded decisions on a changed build. | Same test, fixture, seed, and decisions. The current execution must exercise previously violated checks and satisfy required properties for exit 0. |

### Verify the collector correction across two builds

From the checkout root, run the regression workflow locally.

```sh
python3 scripts/everett-ci.py regression .gosim/ci-regressions
```

The workflow builds the unchanged baseline and replays the reviewed fixture.
It saves a witness for that build and confirms exact replay. It then copies
the checkout into a temporary directory, changes the one line that clears the queue,
runs the standalone Go tests, and builds the corrected worker. Both workers
use the same harness, peer, preservation check, seed, and decisions. The
patch preserves records collected after the acknowledged batch was prepared.
[Reviewed failing fixture](synthetic-regressions/overlap-lost-record.json)

| Report | Exit | Evidence |
| --- | ---: | --- |
| `lost-record.json` | 1 | The reviewed decisions reproduce the omission of B on the baseline. |
| `baseline-exact.json` | 1 | The baseline exactly reproduces `baseline-witness.json`. |
| `corrected-exact.json` | 2 | Exact replay rejects the changed build identity. |
| `corrected-regression.json` | 0 | Replaying the original decisions uploads B and satisfies the exercised check. |

The temporary corrected checkout is removed after the run. The checked-in
failure and the baseline witness remain available for inspection.

An exact replay of a known fault can succeed at reproducing the trace and
still exit 1 because the property is violated. Inspect the report when
replay exits 2. A changed build, a missing trigger, and trace divergence
have different implications for the next run.

## Explore an action-order scenario

This facility registers named actions with `scenario.RunTest` and explores their order. For normal-program testing, use `scenario.RunWorkload` and `everett fuzz` above.

Install the CLI from the published module, then add the SDK in your test module.

```sh
GOTOOLCHAIN=go1.26.12 go install github.com/jalsol/everett/cmd/everett@v0.1.1-0.20261216180142-c7360108954a
go get github.com/jalsol/everett/scenario@v0.1.1-0.20261216180142-c7360108954a
```

In a top-level Go test, call `scenario.RunTest(t, plan)`. The plan names the
actions Everett can order and the check to run afterward. Run both commands
from the package containing the test.

```sh
go test
everett explore --test TestOrder --format text
```

`go test` runs one legal order. Everett compiles the ordinary Go test
binary and starts a fresh test process for each order. Use `--package` to
select a package from the test module's root.
[Standalone checkout example](https://github.com/jalsol/everett-checkout-example)

Each named action runs once. Use `After: []string{"open-cart"}` to declare a
prerequisite. Increase `--depth` and `--runs` for larger plans. Put
`RunTest` at the end of the test, return a `Check` error for a property
violation, and use `t.Cleanup` for cleanup. An action error makes that order
incomplete.

Project tests run with Go's native runtime. Everett explores the order of
the registered actions. For overlap within an action, use the SDK below to
control a checkpoint. You can inspect a saved finding, replay it exactly on
the same build, or replay it in regression mode after a fix.

## Use the scenario SDK

Import `github.com/jalsol/everett/scenario` to build scenarios in Go tests.
Use `scenario.New("collector")` to create a runner and `Register` to install
named actions with a `Run` function and optional availability predicate.
Actions should honor their context. The SDK uses ordinary Go timers on the
host and virtual time inside a GoSim worker. The bundled collector uses that
worker path, and project tests can use the SDK to coordinate their own
application-specific actions and adapters.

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

Run the Python 3 commands used by the GitHub workflows from the checkout root.

```sh
python3 scripts/everett-ci.py regression .gosim/ci-regressions
python3 scripts/everett-ci.py discovery .gosim/ci-discovery
```

The regression workflow runs on pull requests and pushes to `main`. It
also runs Everett’s worker cancellation self-test, which checks that a
canceled request returns no artifact, the worker exits cleanly, and a
fresh worker can exactly replay the same scenario. It then runs the
two-build procedure above. The scheduled or manually dispatched discovery
workflow runs both policies across three paired seeds. Run the same
commands locally to retain the JSON reports and replay evidence.

[CI and corpus maintenance](exploration.md#ci-invocation) · [Reviewed synthetic corpus](synthetic-regressions/)

## Limits and troubleshooting

| Symptom | What to check |
| --- | --- |
| GoSim worker build fails | Check the error in the JSON report. The build needs the pinned Go toolchain and a C compiler. For an offline build, populate the module cache first. |
| Missing worker during replay | Run `explore` or build the worker for the current checkout with `GOTOOLCHAIN=go1.26.12 go tool gosim build-tests ./internal/replay`. |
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
