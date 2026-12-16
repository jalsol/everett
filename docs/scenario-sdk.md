# Write an Everett test

[Run a complete example](user-manual.md#fuzz-an-ordinary-go-program) first.
A workload is the part of a Go test Everett repeats. Your code starts the
goroutines, calls the application and checks the results.

## Ask for inputs

Inside `Run`, use the supplied `*scenario.WorkloadContext`, called `w` here.

| Call | Everett supplies | Plain Go supplies |
| --- | --- | --- |
| `w.Int(1, 10)` | An integer from 1 through 10 | 1 |
| `w.Choice([]string{"read", "write"})` | One listed string | "read" |
| `w.Bytes(64)` | Up to 64 bytes | Empty input |

Everett saves the values in request order. Replay must consume the same
requests. Changing the order, type or bounds can invalidate a saved case.

## Choose a check

A property is a named expectation. Declare its ID and kind once in
`Workload.Properties`, then use that ID in `Run`.

```go
scenario.RunWorkload(t, scenario.Workload{
    Properties: []scenario.Property{{ID: "balance", Kind: scenario.Always}},
    Run: func(_ context.Context, w *scenario.WorkloadContext) error {
        balance := 100 - w.Int(0, 150)
        w.Always("balance", balance >= 0, "balance after withdrawal")
        return nil
    },
})
```

| Kind | What the campaign checks |
| --- | --- |
| `Always` | The condition runs and is true every time. |
| `AlwaysOrUnreachable` | Whenever the check runs, it must be true. |
| `Sometimes` | The condition is true at least once. |
| `Reachable` | At least one run reports reaching the site. |
| `Unreachable` | Reporting that the site was reached is a violation. |

Checks record evidence and let the test continue. Duplicate or conflicting
IDs invalidate the run. A missing required observation leaves the result
incomplete. Report both true and false outcomes so Everett can tell whether
the check ran.

## Help Everett explore

- Mark the end of setup with `SetupComplete` and label steps with `Event`.
- Use `Coverage` for named states such as a full queue. Use `GuidanceNumber`,
  `GuidanceBool` or `GuidanceJSON` to steer search. Only checks decide correctness.
- `PauseFaults` blocks new injections. Existing faults can continue.
  Call `ResumeFaults` after the check. Register custom hooks with `AddFaultHook`.
  A hook error or panic makes the run incomplete.

See [fault configuration](user-manual.md#environment-faults).
