# Find and replay a collector bug with Everett

Everett explores two orders for saving a record and finishing a sync. It finds
that record B is lost when the collector saves it before the first sync finishes.

## Build Everett

Build the Everett CLI from the repository root on Linux amd64 with Go and
a C compiler. This creates the command you use to select and explore the
bundled collector scenario.

```sh
GOTOOLCHAIN=go1.26.12 go build -o .gosim/everett ./cmd/everett
```

## Find the failure

```sh
.gosim/everett explore --scenario collector --format text
```

`--scenario collector` runs the Go collector in
`examples/collector/product/collector.go`. The GoSim harness calls its
`Collect` and `Sync` methods and controls when the peer acknowledges a
batch. The plain Go demo below uses the same collector with its own peer.
[Collector source](product/collector.go) · [GoSim harness](../../internal/replay/collectorscenario/session.go)

The first `explore` builds the GoSim worker automatically. Later runs reuse
it or rebuild it when the source or configuration changes.

Everett tries both orders. Exit code `1` means it confirmed a violation.
The short summary shows the order and the failed check.

```text
Scenario: collector
Confirmed violation of preserve-unacknowledged-record
  Affected records [B]
  Order: collect B -> finish-sync
  Follow-up expected [B], received []
```

### See the events between decisions

```sh
.gosim/everett explore --scenario collector --format trace
```

The detailed view prints every record in order, including the choices Everett
had at each decision. This excerpt shows the overlap in the middle of the
timeline.

```text
    7. Peer held its reply
    8. Options at decision 1: collect or finish-sync
    9. Choose collect B
    10. Started collect #3
    11. Collector accepted B
    12. Returned from collect #3
    13. Coordinator saw collect #3 finish
    14. Options at decision 2: finish-sync
    15. Choose finish-sync
    16. Peer reply released
    17. Peer acknowledged [A]
```

The default `--format json` includes each history's `decisions` and
`peer_evidence` under `campaign.histories`.

## Inspect and replay it

Copy the artifact path from the printed replay command, then run these
commands.

```sh
artifact='/path/from/the/explore/report'
.gosim/everett inspect "$artifact"
.gosim/everett replay --mode exact "$artifact"
```

In the inspection report, `artifact.expected.records` interleaves the chosen
actions with peer events, including the acknowledgment and the end of the
follow-up sync. Exact replay returns `1` again when it reproduces the failure
with the same trace, verdict, and checksum.
[Report fields and exit codes](../../docs/user-manual.md#read-the-json-report-and-exit-code)

## Run the collector in plain Go

This small program prints both outcomes directly.

```sh
go run ./examples/collector
```

```text
B collected before the first reply. Follow-up sent []
B collected after the first sync.   Follow-up sent [B]
```

[Native demo](main.go) · [Collector source](product/collector.go)

[How the harness controls the peer](../../internal/replay/collectorscenario/session.go) · [Verify the product fix](../../docs/user-manual.md#verify-the-collector-correction-across-two-builds)

## Fuzz an ordinary program

The collector example above uses Everett's explicit action-order scenario API.
For an ordinary Go program, call `scenario.RunWorkload` from a top-level test,
add GoSim's tool dependency and `gosim.json` to the module, and run
`everett fuzz` from that module. [Program fuzzing setup](../../docs/user-manual.md#fuzz-an-ordinary-go-program)
