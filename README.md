# Everett

Everett runs a Go test with different inputs and goroutine schedules. When a
check fails, it saves the inputs and simulation seed so you can reproduce the
failure and try a fix against the same case.

## Does Everett find bugs that GoSim alone misses?

Yes. The [flagship example](https://github.com/jalsol/everett-checkout-example/tree/736a7a6)
runs an ordinary weighted semaphore workload. Everett supplies each request's
weight, hold time and deadline; the workload only declares that a request
fitting the unheld capacity must acquire. All requests start together, so the
simulation seed decides their queue order. Plain `go test` and GoSim alone,
which varies the seed but not the inputs, pass. Everett searches both inputs
and schedules, confirms a violation, and retains an exact replay.

The same workload and 100 candidate executions per mode, on Linux amd64 with Go
1.26.12 and GoSim v0.9.2:

| Mode | What varies | Candidate executions | Exit | Confirmed findings |
| --- | --- | ---: | ---: | ---: |
| plain `go test` | real scheduler, local inputs | 100 | 0 | 0 |
| GoSim alone | simulation seed, local inputs | 100 | 0 | 0 |
| Everett | generated inputs and simulation seed | 100 | 1 | 2, first at candidate 45 |

Everett reruns a violating candidate twice before retaining it. Those
confirmation runs verify reproducibility and are outside the 100-candidate
search budget shared by all three modes. The inputs that found the violation
gave the semaphore capacity 24, a held weight of 1, and requests with weights
9, 24 and 5. The weight-24 request did not fit the 23 free units, queued first,
and timed out; the weight-5 request had already queued behind it. The old
semaphore removed the canceled front waiter without waking the next one. The
workload did not encode that sequence; the generated values and the simulation
seed produced it. With the opposite queue order the weight-5 request would have
acquired first.

[Flagship workload source](https://github.com/jalsol/everett-checkout-example/blob/736a7a6/flagship/flagship_test.go) ·
[Benchmark script](https://github.com/jalsol/everett-checkout-example/blob/736a7a6/benchmark.sh) ·
[Full example README](https://github.com/jalsol/everett-checkout-example/tree/736a7a6)

## Quickstart: can a canceled semaphore waiter strand the next one?

Yes. The [semaphore example](https://github.com/jalsol/everett-checkout-example/tree/736a7a6)
vendors `golang.org/x/sync/semaphore` from before its 2020 cancellation fix.
A request for 10 units is first in line, then canceled while 9 units are free.
The old code removes it but never wakes the following request for 1 unit, so
that request sleeps until its own context ends. The bug is
[golang/go#37852](https://github.com/golang/go/issues/37852); upstream fixed it
in [`43a5402`](https://github.com/golang/sync/commit/43a5402ce75a95522677f77c619865d66b8c57ab).
This workload deliberately encodes the known sequence, so it is the quickstart.

In a local run on Linux amd64 with Go 1.26.12, Everett confirmed the violation,
exact replay reproduced it, and regression replay against the upstream fix
passed. The example repository commits the finding artifacts and their full
evidence under `.gosim/findings/`.

| Test | What happened | Recorded assertion detail |
| --- | --- | --- |
| TestCancellation, seed 1 | Cancel the 10-unit waiter at the head, then request 1 | `large request canceled, 9 units available, acquire(1) returned context canceled` |

## Reproduce the quickstart

Use Linux amd64 with Go and a C compiler. The example pins the workload and CLI
to the same Everett revision. The first build can take a while.

```sh
git clone https://github.com/jalsol/everett-checkout-example
cd everett-checkout-example
git checkout 736a7a6
export GOWORK=off GOTOOLCHAIN=go1.26.12
go test ./...
GOBIN="$PWD/.gosim/bin" go install github.com/jalsol/everett/cmd/everett@v0.1.1-0.20261216183828-64438e3bf68e
go mod download all
everett=.gosim/bin/everett
"$everett" fuzz --test TestCancellation --seeds 1-3 --runs 3 --wall 60s --format text --output .gosim/findings/semaphore
```

The quickstart test and its fuzz campaign both exit 1; the flagship test passes
under plain `go test`. The committed artifacts let you inspect and replay the
quickstart finding without re-running the campaign:

```sh
"$everett" inspect .gosim/findings/semaphore/everett-192955268/finding-1.json
"$everett" replay --mode exact .gosim/findings/semaphore/everett-192955268/finding-1.json
```

Exact replay exits 1. Look for `evaluations` and its `detail` field in the JSON.
Keep new findings under `.gosim/` so they don't change the build identity.

## Check the upstream fix

From the same directory, apply the upstream fix and replay the saved quickstart
artifact:

```sh
git apply upstream-fix.patch
"$everett" replay --mode regression .gosim/findings/semaphore/everett-192955268/finding-1.json
git apply -R upstream-fix.patch
```

Regression mode allows the changed build while keeping the test, seed, input
decisions and property catalog. The saved case returns `satisfied` (exit 0) and
`large request canceled, 9 units available, acquire(1) returned <nil>`.

[Semaphore examples](https://github.com/jalsol/everett-checkout-example) ·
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
