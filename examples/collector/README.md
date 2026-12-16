# Collector overlap example

The collector product is an ordinary Go package.
A successful `Collect` accepts a record into memory. A full `Sync` offers
every record pending at its start and returns successfully without calling the
peer when the queue is empty. A successful peer reply acknowledges exactly the
batch it received. Run the native build and tests offline in a temporary Go
module with `python3 examples/collector/check-product.py` from the checkout root.
[Collector source](product/collector.go)

The harness calls the product through its public API. Its peer
copies the upload containing **A** and then holds the reply at
`batch-prepared`. The product's queue lock is free, so `Collect` can accept
**B** while the peer waits. Choosing `finish-sync` releases the reply and joins
the first sync. Teardown cancels the held reply when a run stops at a frontier.
[Harness source](scenario.go)

The baseline clears the whole queue once the peer acknowledges the first
batch. If B is accepted before the reply, that clear removes B too.

## How discovery finds it

`run.py` runs `.gosim/everett explore` with no saved failing history.
Each worker run replays the decisions recorded so far, then stops at the next
choice boundary and reports the actions that are available there. Discovery
keeps a frontier of untried choices, adds one child for each choice, and
verifies that the child run shares the parent's recorded prefix. The example
starts with sync held at `batch-prepared`, so the first boundary is the same
one shown above:

```text
sync held at batch-prepared
├─ collect → finish-sync → follow-up uploads [] → violation
└─ finish-sync → collect → follow-up uploads [B] → satisfied
```

Discovery tries both orders and finds the violation in the first branch
without being told the failing order. It then reruns that history twice to
confirm it reproduces the same verdict and saves the confirmed artifact for
inspection and exact replay.

## Where the collector is started

There is no `main` in this directory. GoSim runs the collector as a worker
test. `run.py` builds the `everett` CLI and the worker from `internal/replay`;
the worker entry is `TestCollectorWorker`, which calls `collector.Begin` from
this package and reports each boundary back to the CLI. The CLI chooses the
actions, records the decisions, and replays the resulting history.

## Discover and replay the failure in GoSim

On Linux amd64 with a C compiler and Python 3, run the full
demo from the checkout root. It builds the pinned worker, gives Everett the
two available choices, and starts discovery without a saved failing history.

```text
python3 examples/collector/run.py
```

The Python runner checks both completion orders and their shared prefix,
then confirms that only the overlap omits B. It inspects the artifact and
compares the exact replay's trace, verdict, and checksum with the saved run.
It writes all reports and findings under `.gosim/demo/` at the checkout root.
Start with `explore.json` to find the saved artifact, or read
`inspected.json` for the decisions and trace together.

After replaying the saved artifact, the runner prints the failing scenario
with the expected records and the peer's actual uploads.

```text
Failing scenario: collect -> finish-sync
Expected follow-up: [B]
Observed follow-up uploads: []
```

[CLI flags, replay modes, and troubleshooting](../../docs/user-manual.md)
