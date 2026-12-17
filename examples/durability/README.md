# Does an acknowledged write survive a crash?

The store writes one key and acknowledges it before syncing. A client outside
the simulated machine remembers the acknowledgement. After the crash, a new
instance reads the key from disk. An absent key or a different value violates
`acknowledged-write-survives`. A missing acknowledgement or recovery read makes
the run incomplete.

From the Everett checkout on Linux amd64, run the following commands with
a C compiler available. The example module uses this checkout's SDK.

```sh
export GOTOOLCHAIN=go1.26.12 GOWORK=off
go build -o .gosim/everett ./cmd/everett
cd examples/durability
../../.gosim/everett fuzz --test TestDurability --fault-profile faults.json --runs 12 --wall 2m --format text
```

Expect exit 1 for a confirmed violation. The filesystem samples pending writes,
so some seeds may retain the value. Run the printed exact replay command before
editing any files. It should reproduce the violation and exit 1. In the finding
JSON, look under `program.events` for the acknowledgement between `node-start`
and `node-crash`, followed by `node-restart` with generation 2.

In [store_test.go](store_test.go), change `syncBeforeAck` to `true`. This syncs
the file and its parent directory before acknowledging the new key. Rerun the
printed command with `--mode regression` using the same finding. Expect exit 0
and a satisfied property. Restore the flag to run the broken example again.

From the repository root, `go test ./cmd/everett -run TestDurabilityReplay`
exercises both versions in a temporary module. Plain `go test` inside the
example skips the workload because it needs a simulated crash.

## Explore disk images at the acknowledgement

From this directory, with `syncBeforeAck` set to `false`, run the
[explicit checkpoint example](checkpoint_test.go). It needs no fault profile.

```sh
../../.gosim/everett fuzz --test TestCrashStates --runs 1 --wall 2m --format text
```

One execution checks up to 64 possible filesystem images immediately after
the acknowledgement. The text report shows whether the iterator ran out of
images or hit the budget. Run the printed exact replay, then enable
`syncBeforeAck` and repeat with `--mode regression`. Syncing may reduce the
number of possible disk images. The [SDK guide](../../docs/scenario-sdk.md#check-filesystem-crash-states)
explains the evidence and limits.

## Discover crash points automatically

With the CLI built as above, run this command from `examples/durability`.

```sh
../../.gosim/everett fuzz --test TestAutomaticRecovery --crash-points auto --runs 6 --format text
```

The [workload](auto_test.go) acknowledges a write before syncing it. Discovery
observes five calls. The first two precede the acknowledgement. Crashing
after the audit write can lose the acknowledged value. Replay the confirmed
finding in exact mode, then set `acknowledgeEarly` to `false` and run the same
command in regression mode. At that point the fixed client has received no
acknowledgement yet. Restore the flag to reproduce the bug.
