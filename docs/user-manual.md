# Everett user manual

Everett fuzzes an ordinary Go program's inputs and environment under a
deterministic simulator, checks declared properties, and saves reproducible
failures. A normal top-level Go test calls `scenario.RunWorkload`, and
`everett fuzz` supplies inputs and environment choices across fresh GoSim
workers.

1. [Build Everett](#build-everett)
2. [Fuzz an ordinary Go program](#fuzz-an-ordinary-go-program)
3. [Environment faults](#environment-faults)
4. [Inspect and replay a program finding](#inspect-and-replay-a-program-finding)
5. [Program CI result contract](#program-ci-result-contract)
6. [Run in CI](#run-in-ci)
7. [Limits and troubleshooting](#limits-and-troubleshooting)

## Build Everett

Use Linux amd64 with Git, Go, and a C compiler. Everett uses Go 1.26.12 and
GoSim v0.9.2. The first run can download the pinned toolchain and
dependencies. Once the module cache is populated, builds and workers run with
`GOPROXY=off`. The [semaphore examples](https://github.com/jalsol/everett-checkout-example)
pair a short quickstart with a flagship benchmark: plain Go and GoSim alone pass
the same workload, a simple random-input control finds failures under GoSim, and
Everett confirms more failures from its input-and-schedule search.

Run these commands from the checkout root to build the current CLI.

```sh
GOTOOLCHAIN=go1.26.12 go build -o .gosim/everett ./cmd/everett
```

For a normal program in another module, install the CLI at the same version as
the SDK; the examples show the complete module setup.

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
go get github.com/jalsol/everett/scenario@main
GOTOOLCHAIN=go1.26.12 go install github.com/jalsol/everett/cmd/everett@main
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
| `--campaign-seed` | `1` | Seed host search choices and, by default, fresh input candidates. |
| `--input-seed` | `0` | Base independent input-decision seed for fresh candidates. |
| `--policy` | `guided` | Use `guided` or `uniform` parent selection. |
| `--format` | `json` | Use `text` for a short report or `trace` for detailed output. |
| `--output` | `.gosim/findings` | Choose where retained findings are stored. |

The worker module must declare GoSim's tool dependency and configuration.
Everett reports a setup error naming the missing `go.mod` tool statement or
`gosim.json` field before it executes the workload. The product package itself
does not need Everett or GoSim imports; only the test harness calls the SDK.

While a campaign has no novelty evidence, it samples fresh input candidates
instead of mutating one starting tape. A run that reaches a new coverage point,
improves guidance, encounters a new fault or violates a property becomes a
corpus parent; later runs mutate it, with periodic fresh candidates for
exploration.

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

## Run in CI

Run the repository tests from the checkout root.

```sh
export GOTOOLCHAIN=go1.26.12
go mod download all
go test ./...
```

For a workload module, run `everett fuzz` from that module and use the exit
code contract above. Keep generated findings under `.gosim/` or outside the
module so they do not change GoSim's build identity. Use `--format json` for
machine-readable summaries and inspect `findings[].replay` for replay commands.

## Limits and troubleshooting

| Symptom | What to check |
| --- | --- |
| GoSim worker build fails | Check the setup error. The workload module needs the GoSim tool dependency, `gosim.json`, the pinned Go toolchain, and a C compiler. For an offline build, populate the module cache first. |
| Missing GoSim tool dependency or `gosim.json` | Run the setup commands in [Fuzz an ordinary Go program](#fuzz-an-ordinary-go-program) and add `gosim.json` next to the workload module's `go.mod`. |
| Module lookup disabled | Run `go mod download all` with network access before setting `GOPROXY=off`. Check for a stale exported `GOPROXY` on a fresh checkout. |
| Generated files changed the build identity | Keep findings and artifacts under `.gosim/` or outside the workload module. GoSim hashes local module files, and `.gosim/` is excluded. |
| `wall-time-limit` or `run-limit` | Read `program.remaining` and adjust the corresponding budget. Preserve incomplete results when comparing campaign outcomes. |
| Exact replay reports an incompatible identity | Use the original build and recorded configuration for exact replay. Use regression mode when evaluating a fix on a changed build. |
| Property was unevaluated or incomplete | Check the declared catalog and assertion sites. Use `inspect` to see the recorded verdicts and evidence. |
| Unsupported fault class | Enable the required `net` or `fs` feature in the workload module's `gosim.json`, or remove the class from the fault profile. |
| Invalid artifact or input too large | Use the artifact from the fuzz report. The reader caps program artifacts at 512 KiB. |

A worker run has a one-second virtual deadline and a two-second wall-clock
deadline for its metatest exchange. Request and response payloads are bounded.
A timed-out, truncated, or invalid run is incomplete and never certifies
success.

Everett’s evidence applies to the exercised runs and modeled runtime behavior.
Hardware timing, physical flash durability and fleet behavior need separate
validation.

[OpenSpec behavior contracts](../openspec/specs/)
