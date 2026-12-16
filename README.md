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
version=v0.1.1-0.20261216201226-b3f049e89e69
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
