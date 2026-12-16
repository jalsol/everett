# Everett

*One program. Many possible worlds.*

Everett fuzzes an ordinary Go program's inputs and deterministic simulated
environment. The workload keeps its own control flow and concurrency, declares
the properties that should hold, and asks for inputs where it uses them.
Everett runs a fresh GoSim worker for each candidate, confirms violations with
two exact reruns, saves replayable artifacts, and reports them through a CI
contract.

[User manual](docs/user-manual.md) ·
[Checkout example](https://github.com/jalsol/everett-checkout-example)

## Fuzz a normal program

Write a normal top-level Go test that calls `scenario.RunWorkload`. The
workload declares its property catalog and requests fuzzed values where it uses
them. Everett supplies the input tape and simulation seed; it never synthesizes
or reorders application calls.

The checkout example includes the GoSim tool dependency, `gosim.json`, a
single-threaded request-sequence workload, and an application-owned concurrent
workload.

```sh
cd everett-checkout-example/harness
../.gosim/bin/everett fuzz --test TestCartRequests --seeds 1-3 --runs 10 --wall 60s --format text
```

Keep findings under `.gosim/` or outside the workload module so generated files
do not change GoSim's build identity. [Program fuzzing setup](docs/user-manual.md#fuzz-an-ordinary-go-program)

## Workflow

- [Environment faults](docs/user-manual.md#environment-faults): deterministic
  profiles for network, machine and filesystem behavior plus user hooks.
- [Inspect and replay](docs/user-manual.md#inspect-and-replay-a-program-finding):
  read a finding without running the target, replay it exactly, or evaluate a
  fixed build in regression mode.
- [CI result contract](docs/user-manual.md#program-ci-result-contract): exit
  codes and retained replay commands for required properties and findings.

The product package stays an ordinary Go package. Only the test harness calls
Everett's SDK, and plain `go test` runs the workload once with local values.

## Run the tests

Use Linux amd64 with Go 1.26.12 and a C compiler.

```sh
export GOTOOLCHAIN=go1.26.12
go mod download all
go test ./...
```

The normal-program workflow is specified by the active OpenSpec change in
`openspec/changes/fuzz-normal-programs/`.
