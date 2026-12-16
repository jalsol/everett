# Collector overlap example

A collector saves records in a queue and sends them to a peer in batches.
Here, sync prepares a batch containing **A**. While that batch is in flight,
another operation can save **B**. The peer acknowledges A. The question is
whether the collector still has B afterward.

**Guarantee.** Removing an acknowledged batch must preserve every durable
record outside that batch. The check uses the durable-commit events and the
peer’s acknowledgments to determine which records should remain, then compares
that expectation with the final queue.

## Run the example

From this directory, run the four cases with the Everett Go SDK and the
pinned Go toolchain. The program prints the decisions, final queue, and
property result. This run uses ordinary Go concurrency and needs Python 3,
Go, and the Everett checkout. The Python runner checks all four printed outcomes.

```text
python3 run.py sdk
```

The deliberate violation is part of the demonstration. The program exits 0
when all four scenarios finish and prints the property result for each.

| Fixture | Decisions after batch preparation | Final queue | Preservation |
| --- | --- | --- | --- |
| Clean | Finish sync, then collect B | `[B]` | Satisfied |
| Clean | Collect B, then finish sync | `[B]` | Satisfied |
| Faulty | Finish sync, then collect B | `[B]` | Satisfied |
| Faulty | Collect B, then finish sync | `[]` | Violation |

## Follow one run

```mermaid
sequenceDiagram
    participant C as Collector queue
    participant S as Sync
    participant P as Peer
    Note over C: A is committed
    C->>S: Copy batch containing A
    Note over S: Hold at batch preparation
    Note over C: B commits while sync is held
    Note over S: Release checkpoint
    S->>P: Send batch containing A
    P-->>S: Acknowledgment for A
    S->>C: Apply acknowledgment
    alt Clean collector
        Note over C: Remove A, leaving B
    else Faulty collector
        Note over C: Clear queue, losing B
    end
```

1. `Begin` commits A, starts sync, and waits for the `batch-prepared`
   checkpoint. Sync has copied just A into the batch. The checkpoint holds
   sync outside the queue lock so a concurrent collection can proceed.
2. The runner can choose `collect-b` or `finish-sync`. Collecting B
   commits it and waits for that operation to finish. Finishing sync
   releases the checkpoint and waits for the peer acknowledgment and
   local queue update. The second choice does the action left over.
3. The peer acknowledges only the IDs in the prepared batch. The clean
   collector removes just those IDs. The faulty collector clears the whole
   queue. If B committed before that clear, it disappears.
4. `CheckPreservation` evaluates the final queue. B still has a durable
   commit and no delivery acknowledgment, so an empty queue violates the
   guarantee.

[Scenario and decisions](scenario.go) · [Collector and peer](fixture.go) · [Four-case driver](cmd/demo/main.go) · [Fixture tests](fixture_test.go)

## Discover and replay the failure in GoSim

On Linux amd64 with a C compiler and Python 3, run the full
demo from this directory. It builds the pinned worker, gives Everett the
two available choices, and starts discovery without a saved failing history.

```text
python3 run.py gosim
```

The Python runner checks whether B remains in the final queue in each of the
four simulated cases. It then
checks the clean and faulty campaigns, an incomplete campaign, artifact
inspection, and exact replay of the fault. It writes all reports
and findings under `.gosim/demo/` at the checkout root. Start with
`faulty.json` to find the saved artifact, or read `inspected.json` for the
decisions and trace together.

[CLI flags, replay modes, and troubleshooting](../../docs/user-manual.md)
