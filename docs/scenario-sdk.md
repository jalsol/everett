# Write a workload with the scenario SDK

Use a workload when you know a rule the application must obey. For example,
a conversion can silently lose information without causing a panic. A workload
lets you tell Everett which result would be wrong.

Your Go test controls setup, call order and goroutines. Everett supplies
inputs, varies the simulated schedule and records the checks you make.
See the [mixed campaign example](../README.md#try-a-mixed-campaign).

## Catch a lossy conversion

[Build the CLI](../README.md#install-from-source) first. Start in an empty
directory and keep the same shell for the rest of the example. The SDK in
`v0.2.0` provides the workload API used here.

```sh
export GOTOOLCHAIN=go1.26.12 GOWORK=off
go mod init example.com/bytecheck
go get github.com/jalsol/everett/scenario@v0.2.0
go get -tool github.com/neria-cloud/gosim/cmd/gosim@v0.9.2
echo '{"schema":2,"features":["rt"],"simulation_os":"linux"}' > gosim.json
```

In an existing module, keep your `go.mod` and merge the required features
into your existing `gosim.json`. Use your package name in the test file.

### Declare the rule

The test makes a deliberately false claim. Every integer from 0 through 511
should survive a conversion to a byte and back.

```sh
cat > byte_test.go <<'GO'
package bytecheck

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

Plain `go test` runs the workload once. It chooses the lower bound, so the
test passes with `n = 0`. Now let Everett search the range.

```sh
everett fuzz --test TestByte --seeds 1-10 --runs 10 --wall 60s --format text
```

Expect a confirmed `round-trip` violation and exit `1`. A byte can hold
values up to 255. For example, converting 256 to a byte gives 0.

### Replay before and after the fix

In this fresh example, select the first finding. In a project with previous
runs, use the exact path printed by the campaign.

```sh
casefile=$(find .gosim/findings -name finding-1.json -print -quit)
everett inspect "$casefile"
everett replay --mode exact "$casefile"
```

Exact replay should return `1` again. Widen the conversion to 16 bits and
try the same input on the changed build.

```sh
sed -i 's/int(byte(n))/int(uint16(n))/' byte_test.go
everett replay --mode regression "$casefile"
```

Expect `"result": "satisfied"` and exit `0`. This verifies the saved case.
Run the fuzz command again to search for other failures.

## Choose inputs

Inside `Run`, the argument `w` is a `*scenario.WorkloadContext`.

| Call | Everett supplies | Plain Go supplies |
| --- | --- | --- |
| `w.Int(1, 10)` | An integer from 1 through 10, inclusive | `1` |
| `w.Choice([]string{"read", "write"})` | One of the listed strings | `"read"` |
| `w.Bytes(64)` | Up to 64 bytes | Empty input |

Everett records requests in order. Keep their types, bounds, options and
order stable when checking a fix. If a code change introduces a new input
request before the saved one, replay can no longer match the sequence.

## Choose a property

Declare each property once in `Workload.Properties`. Use the matching method
and ID inside `Run`. In the example, `scenario.Always` pairs with
`w.Always("round-trip", condition)`.

| Kind | What to report |
| --- | --- |
| `Always` | A condition that must hold every time you evaluate it. |
| `AlwaysOrUnreachable` | A condition on a path that may never run. Any false evaluation violates it. |
| `Sometimes` | A condition you want to see true at least once during the campaign. |
| `Reachable` | Whether execution reached a particular state at least once. |
| `Unreachable` | Whether execution reached a forbidden state. A true observation violates the property. |

Checks record observations and let the workload continue. Report both true
and false outcomes. For example, call `w.Reachable("queue-full", depth == capacity)`
on every observation. Calling it only when the queue fills leaves no record
of checks made while it was empty.

Keep the same IDs and kinds across runs. Duplicate declarations or a changing
property list invalidate the campaign. A property with no observations can
appear as `unexercised`.

## Explain a run and guide the search

Call `w.SetupComplete()` when initialization ends. Use `w.Event` to record
what happened and `w.Coverage` to mark states worth exploring again.
For example, a queue workload can encourage higher occupancy while checking
that the queue stays within its capacity.

```go
w.Event("enqueue", map[string]string{"queue": "orders"})
w.GuidanceNumber("depth", float64(depth), scenario.Higher)
if depth == capacity {
    w.Coverage("queue-full")
}
w.Always("within-capacity", depth <= capacity)
```

Declare `within-capacity` as `scenario.Always` before using this snippet.
Guidance affects which inputs Everett tries next. Only the property decides
whether the observed depth violates the rule.

| Method | Direction |
| --- | --- |
| `GuidanceNumber` | `scenario.Higher` or `scenario.Lower` |
| `GuidanceBool` | `scenario.True` or `scenario.False` |
| `GuidanceJSON` | `scenario.Change`, `scenario.Higher` or `scenario.Lower` |

## Control fault injection

Declare simulated machines in `Workload.Nodes`. Register custom actions with
`w.AddFaultHook(name, hook)`, where `hook` is a `func() error`. A hook error
or panic leaves the run incomplete.

Use `w.PauseFaults()` to prevent new injections during a sensitive step.
Existing faults can continue. Call `w.ResumeFaults()` when the step finishes.
See [environment faults](user-manual.md#environment-faults) for the profile
format and supported fault classes.

### Observe node recovery

Treat each simulated node as a long-running service. Each boot invokes
`Node.Run` with a fresh context. A return (including a nil error) or a
self-initiated exit during the workload is unexpected and makes the run
incomplete. Returned errors identify the node in the diagnostic.

The finding's `program.events` includes `node-start`, injected `node-stop` or
`node-crash`, and `node-restart` with virtual time, node name and generation
(starting at 1). Exact replay compares the ordered events. Wait for an
application response from the new generation before asserting recovery.
Keep the expected state in the client and reconstruct service state from disk
on every boot. Data captured by the node closure can survive a simulated crash.

### Check filesystem crash states

Call `CheckCrashStates` from the workload after an explicit signal, such as a
write acknowledgement. Enable `rt` and `fs` and omit scheduled fault classes.
The call crashes the named node immediately and leaves it down. Use another
live node for another checkpoint. Wait for the call to return before ending
the workload. Overlapping and nested checks are invalid.

```go
report, err := w.CheckCrashStates("store", scenario.CrashOptions{MaxStates: 64},
    func(ctx context.Context, state scenario.CrashState) error {
        data, err := os.ReadFile("key")
        if err != nil && !errors.Is(err, os.ErrNotExist) {
            return err
        }
        w.Always("acknowledged-write-survives", string(data) == "value")
        return nil
    })
if err != nil {
    return err
}
w.Event("recovery-checked", map[string]string{
    "states": fmt.Sprint(report.Checked),
    "exhausted": fmt.Sprint(report.Exhausted),
})
```

Each callback runs in a new machine with a restored filesystem. Reopen the
store inside the callback. Captured variables can survive between callbacks,
so keep the expected value in the client and read the actual value from disk.
The callback receives the source node name and one-based `Checkpoint` and
`Index`. Return errors for checks that could not run. Use assertions for
application failures, which still allow other images to be checked.

`MaxStates` must be positive. `Exhausted` means GoSim had no more images at
this checkpoint. A partial result only covers the checked prefix. A passing
assertion on that prefix says nothing about the remaining images. Normal worker
time and response size limits still apply. Use a small budget to start.

Findings store `program.crash_checks` in checkpoint order and tag recovery
evaluations with `checkpoint` and `state`. Exact replay regenerates the images
and compares ordered evidence. Regression replay keeps the targets and budgets
and can check a different number of images. A previously violated recovery
property must run on every checked image at the corresponding checkpoint.
State numbers are local to one enumeration, so avoid using them as durable
identifiers across builds.

### Explore crash points automatically

Use this checkout's SDK and CLI together. Define a long-running `Node.Run`
and give the node a `Recover` callback. Everett runs the callback on a fresh
machine for each restored image of that node. Read the actual value from the
restored disk and compare it with what the surviving client knows.

```go
node.Recover = func(ctx context.Context, w *scenario.WorkloadContext, state scenario.CrashState) error {
    data, err := os.ReadFile("key")
    if err != nil && !errors.Is(err, os.ErrNotExist) {
        return err
    }
    w.Always("acknowledged-write-survives", !acknowledged || string(data) == "value")
    return nil
}
```

During discovery, `Workload.Run` should wait for the operations of interest
to finish. During targeted runs, Everett stops the selected node and cancels
the driver's context. Select on `ctx.Done()` when waiting for a response
and return `ctx.Err()` on cancellation. Everett waits for the driver to
return before running recovery. A driver that keeps waiting for the crashed
node can time out. Do not share locks with the client that could be held
across a crash. See the [complete workload](../examples/durability/auto_test.go).

Enable `rt` and `fs`. Select a single named test and omit fault profiles
and explicit `CheckCrashStates` calls. Only nodes with `Recover` contribute
crash points. Calls made during recovery are outside the discovery trace.

#### Instrumentation limits

Everett type-checks the selected package, its tests and their main-module
dependencies in a temporary copy. To follow storage operations into other
modules, use `--crash-points auto --crash-deps example.org/storage,example.org/wal`.
Use exact module paths, including any major version suffix. Reachable
packages from each selected module participate even through unselected
wrappers. A site such as `example.org/storage/store.go:17:9` identifies
the original call. Replay restores the selection from the finding.

Everett wraps direct calls to `os.Create`,
`os.WriteFile`, `os.Mkdir`, `os.Rename`, `os.Remove` and the `*os.File`
methods `Write`, `WriteString`, `WriteAt`, `Sync` and `Truncate`. Successful
calls count in observed order. Empty writes through file methods and failed
calls do not count. Each loop iteration can contribute a separate point.

These are Go API boundaries. A call such as `os.WriteFile` contributes one
point. Internal syscalls, interface dispatch, saved function values, method
expressions, files excluded by the normal Go build and unselected dependencies
are outside coverage. Instrumentation changes scheduling. The calling
goroutine waits at the hook after success, but other goroutines can advance
before the supervisor stops the machine.
