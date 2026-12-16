# Everett

Everett runs a Go test with different inputs and goroutine schedules. When a
check fails, it saves the inputs and simulation seed so you can reproduce the
failure and try a fix against the same case.

## Can a canceled semaphore waiter strand the next one?

Yes. In the [semaphore example](https://github.com/jalsol/everett-checkout-example/tree/fa31481),
the product is vendored `golang.org/x/sync/semaphore` from before its 2020
cancellation fix. A request for 10 units is first in line, then canceled while
9 units are free. The old code removes it but never wakes the following request
for 1 unit, so that request sleeps until its own context ends. The bug is
[golang/go#37852](https://github.com/golang/go/issues/37852); upstream fixed it
in [`43a5402`](https://github.com/golang/sync/commit/43a5402ce75a95522677f77c619865d66b8c57ab).

In a local run on Linux amd64 with Go 1.26.12, Everett confirmed the violation,
exact replay reproduced it, and regression replay against the upstream fix
passed. The example repository commits the finding artifacts and their full
evidence under `.gosim/findings/`.

| Test | What happened | Recorded assertion detail |
| --- | --- | --- |
| TestCancellation, seed 1 | Cancel the 10-unit waiter at the head, then request 1 | `large request canceled, 9 units available, acquire(1) returned context canceled` |

## Reproduce the failure

Use Linux amd64 with Go and a C compiler. The example pins the workload and CLI
to the same Everett revision. The first build can take a while.

```sh
git clone https://github.com/jalsol/everett-checkout-example
cd everett-checkout-example
git checkout 037ec1c
export GOWORK=off GOTOOLCHAIN=go1.26.12
go test ./...
GOBIN="$PWD/.gosim/bin" go install github.com/jalsol/everett/cmd/everett@v0.1.1-0.20261216183828-64438e3bf68e
go mod download all
everett=.gosim/bin/everett
"$everett" fuzz --test TestCancellation --seeds 1-3 --runs 3 --wall 60s --format text
```

The plain test and the fuzz campaign both exit 1. The committed artifacts let
you inspect and replay the finding without re-running the campaign:

```sh
"$everett" inspect .gosim/findings/everett-2410734631/finding-1.json
"$everett" replay --mode exact .gosim/findings/everett-2410734631/finding-1.json
```

Exact replay exits 1. Look for `evaluations` and its `detail` field in the JSON.
Keep new findings under `.gosim/` so they don't change the build identity.

## Check the upstream fix

From the same directory, apply the upstream fix and replay the saved artifact:

```sh
git apply upstream-fix.patch
"$everett" replay --mode regression .gosim/findings/everett-2410734631/finding-1.json
git apply -R upstream-fix.patch
```

Regression mode allows the changed build while keeping the test, seed, input
decisions and property catalog. The saved case returns `satisfied` (exit 0) and
`large request canceled, 9 units available, acquire(1) returned <nil>`.

[Semaphore example](https://github.com/jalsol/everett-checkout-example) ·
[User manual](docs/user-manual.md) ·
[Set up your own Go test](docs/user-manual.md#fuzz-an-ordinary-go-program)

## Fuzz a normal program

Write a normal top-level Go test that calls `scenario.RunWorkload`. The
workload declares its property catalog and requests fuzzed values where it uses
them. Everett supplies the input tape and simulation seed; it never synthesizes
or reorders application calls.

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
