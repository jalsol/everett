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

Use the [pinned build commands](../README.md#run-the-replay-experiment), then rerun the matrix with:

```sh
GOTOOLCHAIN=go1.26.12 GOPROXY=off go test -ldflags=-checklinkname=0 ./internal/replay -run '^TestReplayMatrix$' -v
```
