# Everett

Everett runs a Go test with different inputs and goroutine schedules. When a
check fails, Everett repeats the case twice and saves it so you can test a fix.

## Reproduce a real bug

An older Go semaphore can leave a small request waiting even when enough
capacity is free. Replay the saved failure on Linux amd64 with Git, Go and a C
compiler. The first build downloads the toolchain and dependencies.

```sh
git clone https://github.com/jalsol/everett-checkout-example
cd everett-checkout-example
git checkout b59701d
export GOTOOLCHAIN=go1.26.12 GOWORK=off
GOBIN="$PWD/.gosim/bin" go install github.com/jalsol/everett/cmd/everett@v0.1.1-0.20261216201226-b3f049e89e69
go mod download all
everett=.gosim/bin/everett
casefile=.gosim/findings/flagship/finding-1.json
"$everett" replay --mode exact "$casefile"
```

**Exit 1 is expected.** Request 2 needed 4 units and timed out. In the same
shell, try the upstream fix and restore the original code.

```sh
git apply upstream-fix.patch
"$everett" replay --mode regression "$casefile"
git apply -R upstream-fix.patch
```

Look for `"result": "satisfied"` and exit 0 from replay. Exit 2 means Everett
couldn't verify the case.

## Find the bug yourself

```sh
"$everett" fuzz --package ./flagship --test TestWeightedWorkload \
  --seeds 1-100 --runs 100 --wall 300s --format text
```

GoSim schedules the goroutines. Everett generates request sizes and timing,
checks progress and tries variations of failing inputs. In this run, the
previous search first failed on attempt 45. The updated search failed on
attempt 4 and confirmed 37 cases. They expose **one bug**.

- [Write your first test](docs/user-manual.md)
- [Choose checks and inputs](docs/scenario-sdk.md)
- [Compare Everett with random inputs](https://github.com/jalsol/everett-checkout-example#compare-search-methods)
