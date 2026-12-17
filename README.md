# Everett

Everett is a Go testing tool that searches for failures across inputs and
goroutine schedules. When a check fails, Everett reruns the case twice and
saves the inputs, simulation seed and results so you can reproduce it and
verify a fix.

Write a normal Go test with the `scenario` package. Your code controls the
order of calls and starts its own goroutines. Everett generates input values
and uses [GoSim](https://github.com/neria-cloud/gosim) to control scheduling,
virtual time and optional network, filesystem and machine faults.

## Quickstart

You'll need Linux amd64, Go and a C compiler. Run these commands in the same
shell. The first build downloads Go 1.26.12 and the simulator dependencies.

### Install the CLI and test package

```sh
mkdir everett-demo && cd everett-demo
export GOTOOLCHAIN=go1.26.12 GOWORK=off
go mod init example.com/everett-demo
version=v0.2.0
go get github.com/jalsol/everett/scenario@"$version"
go get -tool github.com/neria-cloud/gosim/cmd/gosim@v0.9.2
GOBIN="$PWD/.gosim/bin" go install github.com/jalsol/everett/cmd/everett@"$version"
echo '{"schema":2,"features":["rt"],"simulation_os":"linux"}' > gosim.json
everett=.gosim/bin/everett
```

### Write a test

A property is a rule you expect your code to follow. Here we deliberately
claim that every integer from 0 to 511 fits in a byte.

```sh
cat > byte_test.go <<'GO'
package demo

import (
    "context"
    "testing"

    "github.com/jalsol/everett/scenario"
)

func TestByte(t *testing.T) {
    scenario.RunWorkload(t, scenario.Workload{
        Properties: []scenario.Property{{ID: "round-trip", Kind: scenario.Always}},
        Run: func(_ context.Context, w *scenario.WorkloadContext) error {
            n := w.Int(0, 511)
            w.Always("round-trip", int(byte(n)) == n)
            return nil
        },
    })
}
GO
go mod download all
go test .
```

Plain Go uses the lower bound, 0, so the test passes. Ask Everett to try
ten cases with different inputs and simulation seeds.

```sh
"$everett" fuzz --test TestByte --seeds 1-10 --runs 10 --wall 60s --format text
```

**Expect exit 1.** Values above 255 lose their high bit during conversion.
Everett prints a replay command for each confirmed failure.

### Reproduce the failure and verify a fix

```sh
casefile=$(find .gosim/findings -name finding-1.json -print -quit)
"$everett" inspect "$casefile"
"$everett" replay --mode exact "$casefile"
```

Exact replay checks the original build and should reproduce the failure
(exit 1). Switch to a wider type and replay the same input on the changed build.

```sh
sed -i 's/int(byte(n))/int(uint16(n))/' byte_test.go
"$everett" replay --mode regression "$casefile"
```

Expect `"result": "satisfied"` and exit 0. Exit 2 means the run was invalid
or incomplete.

## Explore a repository

Preview what Everett can exercise in any Go module without adding an Everett
import, configuration or test to it:

```sh
everett discover ./...
```

The preview lists applications, ordinary tests, literal standard Go ServeMux
routes and eligible free functions, with a reason for every unsupported
signature. Discovery only reads the package listing and syntax; it does not run
initializers or target code. Run it twice to see the same stable order.

Fuzz the same repository with one command:

```sh
everett fuzz ./... --runs 20 --wall 2m --format text
```

Repository mode defaults to 100 runs and a 5 minute exploration budget.
Each target starts at simulation seed 1 and advances on every new attempt.
Supply `--seeds 3,9` to cycle through a fixed list instead. Confirmation
reruns reuse the original seed.

Everett builds a worker when it first schedules a package. Discovery,
workspace setup and builds share a separate five-minute budget. If it runs
out, Everett keeps using ready workers and reports the remaining gaps.

Repository fuzzing copies the module into a disposable workspace, pins GoSim
v0.9.2 and generates a same-package harness there. The original checkout is not
edited, and the copy is removed when the campaign finishes or is cancelled.
The copy is built with a Go 1.26 toolchain accepted by GoSim (`go1.26.9`),
which Go tooling can download through `GOTOOLCHAIN`; the original module's
`go.mod` is not changed.

The campaign prioritizes applications, then gives reserved turns to ordinary
tests and direct function calls:

- **Applications**: compatible main packages register literal method and path
  patterns with `Handle` or `HandleFunc` on the default or an explicit
  `http.ServeMux` in the executable or in packages it imports
  transitively within the module. For example, `everett fuzz ./cmd/server`
  follows routes in `internal/routes` without selecting that package's tests
  or functions. Supported applications start with `http.ListenAndServe`,
  `(*http.Server).ListenAndServe`, or `net.Listen("tcp", address)` followed by
  `http.Serve`/`Server.Serve`. The generated client sends method-correct
  requests through the simulated listener. Loopback and port `0` bindings are
  mapped to simulated listeners. TLS, framework routers and dynamic route
  patterns are outside this adapter; an undiscoverable route is reported as a
  gap. Registrations in imported packages are wrapped through a generated
  shared event sink, so handler entries and panics there are attributed to the
  application too.
- **Ordinary tests**: top-level `TestXxx(*testing.T)` functions run through
  GoSim's test runner with the campaign seeds. They need no `scenario` import,
  and cleanup and `t.Skip` behavior are preserved.
- **Functions**: direct calls use scalar, string, byte slice, slice, struct and
  bounded acyclic pointer arguments. The first turn uses zero values, then
  bounded boundary and nested values. Generic functions, methods, variadics,
  interfaces, maps, channels, function values and imported types are skipped
  with a reason. Direct-call findings are labeled as component findings and do
  not claim the function is reachable from HTTP.

Requests include boundary, empty and malformed paths, queries and JSON bodies.
After a successful create, matching `GET` and `DELETE` resource routes are
grouped and run with the returned scalar id in overlapping simulated clients.
Each case records its seed, resolved requests and handler-entry evidence.
Handler entry, recovered panics, deliberate `http.ErrAbortHandler`, and plain
HTTP 500 responses are kept separate: middleware rejects a request before
dispatch, so it counts as an attempt but not as a reached handler.

### Findings, limits and replay

Every finding carries its origin (`application`, `test` or `component`), target,
failure class, concrete case and seed. Everett requires two matching reruns for
a panic, runtime failure, runtime-reported deadlock or test failure. A timeout,
an unexplained worker loss, a harness fault or divergent confirmation remains
incomplete. Exit 1 means a finding was confirmed; exit 2 means nothing ran or a
runnable target was blocked or incomplete; exit 0 means the selected work
finished without a confirmed finding. Gaps are listed even on success.

Repository fuzzing is for trusted local repositories. It runs through GoSim's
simulated network and filesystem and does not provision credentials or external
services; an unavailable dependency is reported as blocked startup rather than
replaced with a mock. Generated request bodies and responses can contain
sensitive data, so evidence under `.gosim/findings` is written with restricted
permissions. Naming, saving and replaying an artifact works as before:

```sh
casefile=$(find .gosim/findings -name finding-1.json -print -quit)
everett inspect "$casefile"
everett replay --mode exact "$casefile"
everett replay --mode regression "$casefile"
```

Exact replay reconstructs the generated target in a fresh workspace and
rejects changed source, harness or build identity before execution. Regression
replay runs the same concrete case on a changed build. The workspace copy is
gone, but the original module is the trusted local source used to rebuild it.

## Documentation

- [User manual](docs/user-manual.md) — existing modules, CLI flags, CI and troubleshooting
- [Scenario SDK](docs/scenario-sdk.md) — inputs, properties and search guidance
- [Environment faults](docs/user-manual.md#environment-faults) — simulated failures and configuration

## Build from source

From the Everett repository root, run

```sh
GOTOOLCHAIN=go1.26.12 go build -o .gosim/everett ./cmd/everett
GOTOOLCHAIN=go1.26.12 go test ./...
```
