# Everett

Everett runs Go applications, tests and functions under a simulated scheduler.
Give it a package pattern and it generates inputs, varies goroutine schedules
and saves failures you can replay. You can start with a repository that has
no tests.

```sh
everett fuzz ./...
```

Everett can start a Go HTTP service and send requests through its listener.
For a library, it can call functions directly. The report tells you which
path exposed each failure.

## Install from source

Use Linux amd64 with Go and a C compiler. Build from this checkout for
repository exploration. The `v0.2.0` CLI predates `discover` and `fuzz ./...`.

```sh
GOTOOLCHAIN=go1.26.12 go build -o .gosim/bin/everett ./cmd/everett
export PATH="$PWD/.gosim/bin:$PATH"
```

Keep this shell open. Go may download the toolchain and simulator dependencies
on the first run.

## Explore a Go module

From the root of a trusted module, preview the targets and then run them.

```sh
everett discover ./... --format text
everett fuzz ./... --format text
```

Discovery reads source without starting the application. Fuzzing builds a
temporary copy and writes findings under `.gosim/findings/`. You don't need
to add imports, test files or simulator configuration to your project.

To focus on one service, use `everett fuzz ./cmd/server`. Everett follows
routes registered by packages the service imports within the module.
It only selects standalone tests and functions that match the pattern.

## Try a reproducible failure

In a fresh directory, create a library with one function.

```sh
go mod init example.com/average
cat > average.go <<'GO'
package average

func Mean(total, count int) int { return total / count }
GO
everett fuzz ./... --format text
```

The first call uses zero for both arguments. Everett reruns the division by
zero twice, reports a **component** finding and exits with code `1`. Run the
printed replay command before editing the code.

A direct call shows that `Mean(0, 0)` panics. Whether a real caller can pass
an empty collection is a separate question. Look for an **application**
finding to see a failure reached through the running service.

## Where to go next

- [User manual](docs/user-manual.md) covers supported targets, budgets, exit codes and replay.
- [Scenario SDK](docs/scenario-sdk.md) shows how to check a rule Everett cannot infer, such as whether a conversion preserves a value.
- [Environment faults](docs/user-manual.md#environment-faults) explains how to interrupt a simulated network link or crash a machine.

To run Everett's own test suite from this checkout, use
`GOTOOLCHAIN=go1.26.12 go test ./...`.
