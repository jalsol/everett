# Scenario exploration

A campaign starts by running the fixture to its first decision boundary.
Each subsequent run follows a recorded prefix and tries a legal next action.
The controller checks the child's prefix before keeping its observed behavior.
The campaign seed belongs to the host policy. The simulation seed is passed
independently to each GoSim run.

The run limit counts all attempted worker runs, including frontier discovery
and unsuccessful attempts. The depth limit counts coordination decisions.
The wall-time limit applies to the campaign loop and is also passed to its
worker requests. When the campaign deadline ends an in-flight request, the native driver drops
that outcome and drains the response before closing the worker. The separate
native watchdog bounds the drain. Worker cleanup can extend total command time.

A bound leaves an explicit list of untried choices. An interrupted request
returns its choice to that list. Exhaustion of the supported frontier is
reported only after every remaining choice was visited and all prefixes passed
verification.

## Paired baseline and guided benchmark

Both policies used campaign seeds 7, 19, and 43 with paired simulation seeds
108, 120, and 144 on Linux amd64. The fixed-run trials allowed four worker
runs per campaign, leaving one choice unvisited. The equal-time trials allowed
one second per campaign. Both policies finished the five-run fixture within
that cap in all measured trials. Worker startup and confirmation replays were
timed separately from discovery.

Detect is elapsed time to the first preservation violation. Confirm is the
combined time for two independent execution requests, including evidence
comparison. Coverage is states/transitions on the faulty fixture, shown
separately for queue (Q), lifecycle (L), and concurrency (C).

| Budget | Campaign seed | Policy | Detect (ms) | Defects reproduced | Confirm (ms) | Faulty / clean elapsed (ms) | Clean false positives | Coverage Q, L, C |
| --- | ---: | --- | ---: | ---: | ---: | ---: | ---: | --- |
| fixed-run | 7 | uniform-v1 | 326 | 1 | 153 | 326 / 308 | 0 | 3/3, 2/2, 2/2 |
| fixed-run | 7 | guided-v1 | Miss | 0 | 0 | 368 / 377 | 0 | 3/3, 2/3, 2/3 |
| fixed-run | 19 | uniform-v1 | 389 | 1 | 186 | 389 / 329 | 0 | 3/3, 2/2, 2/2 |
| fixed-run | 19 | guided-v1 | Miss | 0 | 0 | 341 / 338 | 0 | 3/3, 2/3, 2/3 |
| fixed-run | 43 | uniform-v1 | Miss | 0 | 0 | 398 / 396 | 0 | 3/3, 2/3, 2/3 |
| fixed-run | 43 | guided-v1 | Miss | 0 | 0 | 373 / 364 | 0 | 3/3, 2/3, 2/3 |
| equal-time | 7 | uniform-v1 | 450 | 1 | 168 | 544 / 424 | 0 | 3/4, 2/3, 2/3 |
| equal-time | 7 | guided-v1 | 552 | 1 | 154 | 553 / 430 | 0 | 3/4, 2/3, 2/3 |
| equal-time | 19 | uniform-v1 | 327 | 1 | 160 | 403 / 383 | 0 | 3/4, 2/3, 2/3 |
| equal-time | 19 | guided-v1 | 466 | 1 | 168 | 466 / 694 | 0 | 3/4, 2/3, 2/3 |
| equal-time | 43 | uniform-v1 | 499 | 1 | 355 | 499 / 843 | 0 | 3/4, 2/3, 2/3 |
| equal-time | 43 | guided-v1 | 825 | 1 | 290 | 825 / 554 | 0 | 3/4, 2/3, 2/3 |

Uniform missed one of three fixed-run trials, and guided missed three. Both
reproduced the same single distinct defect in every equal-time trial.
The clean controls produced zero false positives. Guided coverage of the
lifecycle and concurrency projections was sometimes higher under the run
limit, while uniform found the bug more often in this workload. Retain uniform
as the baseline. These measurements cover one synthetic defect, three paired
seeds, and a finite two-order fixture.

Build the pinned worker before rerunning the benchmark. [Worker build commands](../README.md#run-the-replay-experiment)

```sh
GOTOOLCHAIN=go1.26.12 GOPROXY=off go test -ldflags=-checklinkname=0 ./internal/replay -run '^TestPairedExplorationBenchmark$' -v
```

## Local demo

The collector example gathers the scenario, source, and expected results.
Its GoSim demo builds the pinned worker and runs both collector variants from
an empty history. Use Linux amd64 with a C compiler and Python 3.
[Collector overlap example](../examples/collector/README.md)

```sh
python3 examples/collector/run.py gosim
```

The corrected fixture exits 0 and records new transitions. The faulty fixture
exits 1 after confirming the lost record with two exact reruns. The one-run
campaign exits 2 and lists the untried choices. The script saves every summary
under `.gosim/demo/` and checks that inspecting and replaying the retained
failure work.

The commands can also run separately after the build. The exploration summary
contains the retained artifact path and exact replay arguments.

```sh
.gosim/everett explore --faulty --policy uniform --campaign-seed 7 --simulation-seed 108
.gosim/everett inspect /path/to/finding-1.json
.gosim/everett replay --mode exact /path/to/finding-1.json
```

## CI invocation

Build the worker in the checkout under test. Use explicit regression mode
when replaying an artifact saved against an earlier build. The current build
must exercise and satisfy the preservation check for exit 0. CI can retain
the versioned summary and the original artifact as separate evidence.

```sh
export GOTOOLCHAIN=go1.26.12
go mod download all
export GOPROXY=off
go tool gosim build-tests ./internal/replay
go build -o .gosim/everett ./cmd/everett
.gosim/everett replay --mode regression /path/to/reviewed-synthetic-history.json
```

The change workflow replays two explicitly reviewed synthetic histories. Both
commit B before the sync finishes. The clean fixture must retain B, and the
fault-injected control must reproduce the violation. The separate scheduled
and manually dispatched discovery workflow uses three paired seeds and both
policies. It uploads the versioned report, retained finding, and exact replay
artifact for each confirmed fault.

Run either workflow job locally with Python 3 from the checkout root. Place reports outside
the source tree or under the ignored `.gosim/` directory.

```sh
python3 scripts/everett-ci.py regression .gosim/ci-regressions
python3 scripts/everett-ci.py discovery .gosim/ci-discovery
```

To review a replacement corpus, build the worker and export both independently
replayed controls into a temporary directory. Review the traces and verdicts
before updating the checked-in histories.
[Reviewed corpus](synthetic-regressions/)

```sh
EVERETT_CORPUS_EXPORT="$(mktemp -d)"
export EVERETT_CORPUS_EXPORT
GOTOOLCHAIN=go1.26.12 GOPROXY=off go test -ldflags=-checklinkname=0 ./internal/replay -run '^TestOverlapOrderings$' -v
```
