# Design

## Context

Everett has two execution paths. The bundled collector runs in a GoSim worker and the action-order explorer chooses registered actions; external Go project tests are built with `go test -c` and run natively, using `scenario.RunTest` and `internal/testprotocol` to replay an action order. The normal test framework, GoSim seed selection and the replay/finding machinery are already present, but the external path has no simulator and only explores harness actions.

The new workflow must therefore add a third kind of run without disturbing either existing path: an ordinary Go test built and executed as a GoSim worker, driven by a workload SDK, with recorded inputs and environment settings. The product package stays an ordinary dependency; the workload/harness may depend on the SDK and, when it declares simulated nodes or faults, on GoSim.

## Goals / Non-Goals

**Goals**

- Make an ordinary top-level Go test under GoSim the unit that is repeated, with the program owning its control flow and concurrency.
- Make input and environment choices separately recorded, mutable and replayable.
- Reuse the existing finding, confirmation, report, exit-code and exact/regression replay contracts where they fit.
- Keep the local `go test` fallback usable with no Everett runner.

**Non-Goals**

- Snapshot-and-branch execution. This change uses one deterministic execution per worker run and changes inputs/environment between runs.
- Clock skips, thread-pausing and CPU-modulation faults. They need runtime capabilities GoSim does not currently expose. The profile validates and rejects classes that the selected simulator cannot provide.
- Automatic compiler-level code coverage. GoSim does not currently carry Go's coverage instrumentation through translation, so this slice uses declared coverage points, guidance signals, input-decision coverage and fault encounters. Compiler coverage can become another coverage source later.
- Replacing the action-order SDK or making its artifacts incompatible.

## Decisions

### Run an ordinary Go test as a GoSim worker

Use the same worker path the collector uses, extended to an external package. The target module opts into GoSim with the tool dependency and `gosim.json`; Everett resolves the package, checks/built the worker with `go tool gosim build-tests` (using `lookup-test` when it already exists), records the GoSim build/toolchain/feature identity, and starts a fresh worker for each candidate run with a fixed seed. This matches the fresh-process assumption behind current exact replay and avoids a failed run contaminating the next.

The worker is selected by a new top-level `everett fuzz --test TestName` command. `explore` remains the action-order workflow. Keeping the commands separate avoids guessing whether a test wants action ordering or a normal workload before building it, and leaves existing report consumers alone. A project without the GoSim tool dependency gets a clear setup error rather than a native run silently pretending to be simulated.

### Put the workload contract in `scenario`, with a native fallback

Add a workload entry point to the public SDK. The workload declares its property catalog and then receives a context for input requests, assertions, lifecycle markers, guidance and fault-pause control. Under Everett the context is backed by the worker protocol; with no Everett environment variables it runs once with local values and maps assertions to ordinary test failures. This mirrors the Antithesis SDK's three-handler pattern: platform, local log, no-op. It keeps the same source runnable by `go test`.

A request arrives in the worker through a bounded environment value, and the response is one marked JSON frame written by the workload. The request contains the recorded input decisions, simulation seed, fault profile and replay/bootstrap mode. Keeping the protocol out of temporary files means the `rt`-only GoSim configuration works; an over-limit request or response is invalid rather than truncated. The GoSim-specific fault controller sits behind a build-tagged adapter so native tests compile and run without simulator behavior.

### Make inputs a decision tape, not a hidden PRNG

Every input request consumes a decision from an ordered tape. A workload may request an integer, a choice from a set or a byte sequence; the request records the kind, bound/options and consumed value. Replay supplies the tape in consumption order. A first/bootstrap run may generate a missing tail from the simulated application stream and returns that generated tail in its response; later search runs supply a complete tape. Replay runs do not generate a tail, so a shorter tape is an incomplete execution rather than a different input history.

Mutation works on the recorded tape with the recorded kind: bounded integers stay in range, choices stay members of their set, byte sequences remain byte sequences, and sequence edits alter how many decisions a loop consumes. Environment seeds are independent, so a different scheduler/fault seed can be explored with unchanged inputs. This gives the fuzzer the same two axes the workload sees and prevents a locally seeded PRNG from collapsing many decisions into one platform choice.

### Use GoSim controls for the first fault classes

A versioned fault profile is resolved before a run against the worker identity's enabled GoSim features. The first implementation covers what GoSim exposes: link latency/loss and partitions for network faults, node stop/crash/restart for declared simulated machines, filesystem crash/read-only/sync behavior, and user Go fault hooks. Unsupported classes are rejected. The controller runs as a simulated goroutine on virtual time, derives its schedule from the simulation seed plus a profile digest, and records actual injections rather than only requested rates.

Pausing stops new faults from being scheduled; active faults continue and are recorded as active during the pause. Node faults need node targets, so a workload with no simulated nodes can still use process-level network/filesystem/scheduler faults but not node lifecycle faults. This keeps the profile honest about what the selected worker can do.

### Describe assertions as campaign properties with a declared catalog

Assertions record evidence instead of calling `t.Fatal`. The workload declares every property identity and kind before execution; the assertion site records evaluations, hits and optionally guidance details under that identity. Because the catalog is declared, an assertion that a branch never reaches is still reportable as unevaluated. Across a campaign, Always/AlwaysOrUnreachable fail on any false evaluation, Sometimes/Reachable need at least one satisfying evaluation, and Unreachable fails if reached. A campaign cut short leaves required properties incomplete. These rules extend the existing verdict vocabulary rather than introducing a second result model.

### Guide the next run with evidence the simulator can provide

Record reached declared coverage points, numeric/boolean/JSON guidance values with direction, visited input decisions, injected fault classes and property outcomes. A new program campaign uses a corpus of prior runs and selects parents, mutates tapes, varies environment seeds and fault schedules under reproducible policy seeds. Guided selection favors runs that reach new points or move a guidance value in its declared direction, while still sampling candidates. The existing `--runs`, `--wall` and seed concepts stay familiar; program campaigns also report input-decision and environment coverage so an exhausted run budget is visible. A required Sometimes property prevents a campaign with no interesting execution from looking green.

### Keep findings and replay in the existing envelope

Add a program-run section to the versioned artifact envelope, with its own run version and replay revision. It contains the test/package identity, GoSim build identity and features, seed, input tape, fault profile and resolved injections, lifecycle/coverage/guidance evidence, property catalog and verdicts, and an execution checksum. `inspect` recognizes both existing scenario artifacts and program artifacts. Exact replay requires matching build, simulator configuration, seed, inputs, faults, trace and verdicts; regression replay keeps the seed, inputs and fault profile, allows a changed build and reports current properties. Existing scenario artifacts remain valid and unchanged.

A confirmed program violation is rerun twice from its artifact before being retained, following the current finding behavior. The first slice does not promise input minimization; retaining the exact tape is more valuable than a half-reduced witness until a program-aware reducer exists.

## Risks / Trade-offs

- **External module setup is heavier.** GoSim requires a tool dependency and feature configuration in the workload module. Mitigation: validate it early with an actionable setup error; keep the product package itself dependency-free and keep native `go test` working.
- **The worker evidence path must survive GoSim's `rt` feature.** Environment-carried requests and stdout frames avoid requiring simulated filesystem support for the protocol. Mitigation: set explicit size limits and test large/truncated frames.
- **Fault classes are limited by GoSim.** Profile validation must reject unsupported classes rather than silently downgrade them; the report must list actual injections and any declared support gap. Clock and thread faults remain future work.
- **Declared coverage is weaker than compiler coverage.** A modeler can omit a point that a compiler would discover. Mitigation: report reached declared points separately from compiler coverage and keep the guidance interface open for a later instrumentation source.
- **Input tapes change length when control flow changes.** A saved tape may be consumed differently after a program change. Mitigation: replay compares consumption and marks a divergence incomplete/invalid rather than padding it with fresh values.
- **Normal-program runs need process isolation.** A single worker process that ran two seeds could leak application globals. Mitigation: one fresh worker per candidate run, matching the existing confirmation model; the run budget accounts for the process cost.

## Migration Plan

Introduce the SDK workload API and protocol alongside `scenario.RunTest`. Add the `fuzz` command and program artifact handling without changing `explore` or existing artifact decoding. Validate against a temporary external module that imports the product package and uses GoSim with no extra product changes. Then update the user manual and standalone checkout example to make the normal-program workflow the front door, leaving action-order exploration documented as the explicit scenario facility. Rollback is removal of the new command/workload path; old scenarios, artifacts and replay modes continue to work throughout.
