# GoSim replay experiment

## Exact replay matrix

The reference was the synthetic collector's `commit-first` history at seed 1. Its preservation check ran and reported that record B was lost. The experiment captured the reference on a separate worker, then ran five groups of 20 comparisons. The first comparison in each group used a fresh worker. Each of the other 19 followed an `ack-first` run at a different seed on the same worker.

| Comparison | Matching reruns |
| --- | ---: |
| Build and initial identity | 100/100 |
| Ordered semantic trace | 100/100 |
| Property verdicts | 100/100 |
| Nonempty worker checksum | 100/100 |
| Exact replay | 100/100 |

The matrix exercised five fresh and 95 reused worker runs with 95 intervening seeds. The reference build digest was `25c88d148bf41a610a6d9fa1e66a1a96aef186f8ae8db1a223119ab6b3cf45e4`, its replay revision was `gosim-replay-v3`, and its checksum was `64b022f8882edb41`.

The final native suite also matched 100/100 reruns. Its reference build digest was `05f29e537c0ffee8f7a108140942cd23af79d56f842a428da92a032a42456600` and its checksum was `dadd60fcab6718e4`.

Build the pinned worker, then run the matrix. [Worker build commands](../README.md#run-the-replay-experiment)

```sh
GOTOOLCHAIN=go1.26.12 GOPROXY=off go test -ldflags=-checklinkname=0 ./internal/replay -run '^TestReplayMatrix$' -v
```

## Sibling and drift verification

Two fresh workers shared the prefix through boundary 4. One chose
`commit-first` at the fork. The other took one more observation before choosing
`ack-first`. Their final states and checksums differed. The shared prefix
fingerprint was `135565e4f7710f1ebc6fb2444b4b1fd27bbe3e0bdd8abab97fbac393de485595`.

Removing `ack-first` from the recorded choices at boundary 2 left the recorded
final state intact. Comparing that evidence with a replay rejected the
relationship at boundary 2, record 5. The unchanged evidence passed exact
verification against the same replay.
[Sibling and drift test](../internal/replay/branch_native_test.go)

## Cross-build regression

The test saved the failing execution and rebuilt the collector in a temporary
checkout with the acknowledgment changed to remove only the acknowledged batch.
The saved decisions again committed B before acknowledging A. Exact mode
reported an incompatible build. Regression mode exercised the preservation
check and observed B in the final state. The saved evidence was still
byte-for-byte identical after replay.
[Cross-build test](../internal/replay/regression_native_test.go)

## Reconstruction cost

Measurements ran on Linux amd64 on an Intel Core i5-1135G7 using Go 1.26.12,
GoSim v0.9.2 and the `rt` feature. Each depth used ten runs after one warm-up
run on the same prebuilt worker. Each run reconstructed its prefix from the
initial fixture and executed the same `commit-first` ending. Wall time includes
the request, simulated execution, and evidence decoding in the native adapter.
It excludes worker build and startup.

| Decision boundary | Trials | Minimum | Median | Maximum |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 10 | 91.7 ms | 97.2 ms | 103.7 ms |
| 10 | 10 | 93.3 ms | 96.9 ms | 103.2 ms |
| 100 | 10 | 94.3 ms | 118.5 ms | 139.3 ms |

[Reconstruction timing test](../internal/replay/cost_native_test.go)

## Limits

The evidence covers the exercised histories of one synthetic collector on
Linux amd64 with runtime simulation. The matrix repeats one reference seed
while interleaving other seeds. The sibling test covers a controlled fork,
and the regression test covers one acknowledgment fix. Worker frame payloads
are bounded during emission. The native adapter checks total captured log size
after GoSim returns it. The timing samples come from one machine with a warm
worker. Filesystem, network, flash durability, hardware timing, and fleet
behavior require separate validation.

## Decision

**Go for the overlapping-actions SDK on the pinned runtime-only backend.**
The exact matrix matched 100/100 reruns, the sibling comparison accepted the
shared prefix, the drift check rejected the altered observation at its first
boundary, and the corrected build passed the same preservation trigger.
The full native suite also verified that a stalled fixture produces an
incomplete run and that the next run uses a replacement worker.
