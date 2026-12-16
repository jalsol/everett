# Everett

Everett runs a Go test with different inputs and goroutine schedules. When a
check fails, it saves the inputs and simulation seed so you can reproduce the
failure and try a fix against the same case.

## Does Everett's search beat GoSim alone and random inputs?

Yes, on the [flagship example](https://github.com/jalsol/everett-checkout-example/tree/b59701d).
It runs an ordinary weighted semaphore workload. Everett supplies each request's
weight, hold time and deadline; the workload only declares that a request
fitting the unheld capacity must acquire. All requests start together, so the
simulation seed decides their queue order. Plain `go test` and GoSim alone,
which varies the seed but not the inputs, pass. A simple random-input control
under GoSim sets a stronger bar, and Everett's search finds more failures than
that control in the same budget.

The same workload and 100 candidate executions per mode, on Linux amd64 with Go
1.26.12 and GoSim v0.9.2:

| Mode | What varies | Executions | Exit | Failures |
| --- | --- | ---: | ---: | ---: |
| plain `go test` | real scheduler, local inputs | 100 | 0 | 0 |
| GoSim alone | simulation seed, local inputs | 100 | 0 | 0 |
| GoSim + random inputs | simulation seed, random inputs | 100 | 1 | 17 failing seeds |
| Everett | generated inputs and simulation seed | 100 | 1 | 37 confirmed findings |

Everett samples fresh input tapes while no candidate has produced novelty
evidence. A property violation is novelty evidence, so after a violation Everett
mutates that run's tape, with every fourth run reserved for fresh exploration.
In a 500-candidate run, split into five 100-candidate blocks, Everett confirmed
37, 35, 35, 24 and 29 findings (160 total); the random-input control failed on
17, 12, 18, 10 and 20 seeds in the corresponding blocks (77 total). Each Everett
finding is rerun twice before it is retained, so those confirmation runs verify
reproducibility and are outside the search budget.

The first 100-candidate violation came from capacity 20, a held weight of 1, and
requests with weights 9, 20 and 4. The weight-20 request did not fit the 19 free
units, queued first, and timed out; the weight-4 request had already queued
behind it. The old semaphore removed the canceled front waiter without waking
the next one. The workload did not encode that sequence; the generated values
and the simulation seed produced it. With the opposite queue order the weight-4
request would have acquired first.

[Flagship workload source](https://github.com/jalsol/everett-checkout-example/blob/b59701d/flagship/flagship_test.go) ·
[Benchmark script](https://github.com/jalsol/everett-checkout-example/blob/b59701d/benchmark.sh) ·
[Full example README](https://github.com/jalsol/everett-checkout-example/tree/b59701d)

## Quickstart: can a canceled semaphore waiter strand the next one?

Yes. The [semaphore example](https://github.com/jalsol/everett-checkout-example/tree/b59701d)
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
git checkout b59701d
export GOWORK=off GOTOOLCHAIN=go1.26.12
go test ./...
GOBIN="$PWD/.gosim/bin" go install github.com/jalsol/everett/cmd/everett@v0.1.1-0.20261216201226-b3f049e89e69
go mod download all
everett=.gosim/bin/everett
"$everett" fuzz --test TestCancellation --seeds 1-3 --runs 3 --wall 60s --format text --output .gosim/findings/semaphore
```

The quickstart test and its fuzz campaign both exit 1; the flagship test passes
under plain `go test`. The committed artifacts let you inspect and replay the
quickstart finding without re-running the campaign:

```sh
"$everett" inspect .gosim/findings/semaphore/everett-1372100986/finding-1.json
"$everett" replay --mode exact .gosim/findings/semaphore/everett-1372100986/finding-1.json
```

Exact replay exits 1. Look for `evaluations` and its `detail` field in the JSON.
Keep new findings under `.gosim/` so they don't change the build identity.

## Check the upstream fix

From the same directory, apply the upstream fix and replay the saved quickstart
artifact:

```sh
git apply upstream-fix.patch
"$everett" replay --mode regression .gosim/findings/semaphore/everett-1372100986/finding-1.json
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
