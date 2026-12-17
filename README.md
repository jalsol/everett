# Everett

Everett runs Go tests under a simulated scheduler and saves failures you can replay.
An ordinary test supplies operations and assertions. A scenario workload can also
request inputs, report coverage and check application properties.

## Install from source

Use Linux amd64 with a Go toolchain and C compiler. From this checkout run

```sh
GOTOOLCHAIN=go1.26.12 go build -o .gosim/bin/everett ./cmd/everett
export PATH="$PWD/.gosim/bin:$PATH"
```

## Explore existing tests

From a trusted module, preview the tests and run them under multiple schedules.

```sh
everett discover ./... --format text
everett fuzz ./... --runs 100 --format text
everett fuzz ./checkout --test TestPayment --seeds 1-5 --runs 5
```

Everett prepares a temporary copy with GoSim. Ordinary tests need no SDK
imports. If no tests match, fuzz exits 2. Add a test or ask a coding agent to
write one that starts the service, exercises operations and checks an invariant.
Everett never starts services or calls functions on its own.

## Try a mixed campaign

In a fresh directory, create two tests. The ordinary test checks a known
value. The workload explores an intentionally incorrect claim about conversion
to a byte.

```sh
export GOTOOLCHAIN=go1.26.12 GOWORK=off
go mod init example.com/bytecheck
go get github.com/jalsol/everett/scenario@v0.2.0
cat > byte_test.go <<'GO'
package bytecheck

import (
    "context"
    "testing"

    "github.com/jalsol/everett/scenario"
)

func TestByte(t *testing.T) {
    if int(byte(255)) != 255 {
        t.Fatal("lost a valid byte")
    }
}

func TestRoundTrip(t *testing.T) {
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
go test .
everett fuzz ./... --runs 20 --format text
```

Plain Go uses the lower bound. Everett can choose a value above 255.
A confirmed violation exits 1. Run the printed replay command before editing.
Change the upper bound to 255 only for new campaigns. For regression replay,
keep the input range and fix the operation being tested.

See the [user manual](docs/user-manual.md) for budgets, replay and fault
profiles, and the [SDK guide](docs/scenario-sdk.md) for workload authoring.
Run Everett's own suite with `GOTOOLCHAIN=go1.26.12 go test ./...`.
