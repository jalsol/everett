# Design

## Context

The example collector registers actions, records obligations and exposes private queue snapshots. The overlap worker requires one snapshot at every boundary. Native coverage and the demo interpret those observations as queue depth and contents. Moving the checkpoint alone would leave the worker dependent on privileged access.

## Goals / Non-Goals

**Goals**

Prove that an independent Go package with a normal upload dependency can participate in the existing two-choice campaign. Keep all scheduling and evidence collection outside that package.

**Non-Goals**

No arbitrary process control, automatic interception, new scheduler, general fixture registry or proof of crash durability. The example models in-memory acceptance. Products with partial sync semantics need a different observation strategy.

## Decisions

### Establish a native baseline

Extract a standard-library-only package under `examples/collector/product` with public collection and full sync operations and a peer supplied at construction. Keep the current erroneous clear in the baseline. First test it in an isolated module with an ordinary peer, then use that same source in the worker. A separate package enforces visibility and rules out a same-package test reading private fields. Check dependencies as well as direct imports. GoSim's normal build translation is allowed.

### Hold the reply at the peer

Keep the session and runner in the parent example package. Register wrappers that call the product and record successful returns. Bind the single active sync to its peer in the harness. The peer copies the upload before announcing the existing batch-prepared checkpoint and acknowledges only that copy after release. This avoids sleep-based scheduling. Honor cancellation, disabled holds and frontier teardown. Join the first sync before treating finish-sync as complete.

    first upload [A] held
      +-- collect B --> finish sync --> full sync observes []  (faulty)
      +-- finish sync --> collect B --> full sync observes [B] (faulty)

### Close the observation window explicitly

Successful collection means acceptance. After both choices finish, freeze the set of accepted IDs minus acknowledgments from the first sync. Run one deterministic full sync with no concurrent writers and immediate peer replies. Record its uploads separately so its acknowledgments cannot erase the expectation. This step runs only on complete histories and adds no exploration choice.

A successful full sync promises to offer every pending record. The harness opens a fresh observation window before the call and closes it on return. A closed, intact window with zero uploads is valid empty evidence. A missing window, failed call or truncated trace is inconclusive. Use the existing verdict format with a harness check over these observations. A private snapshot would expose internal state, while a ledger alone would only describe expectations.

### Preserve evidence across builds

Replace mandatory queue frames with public outcomes, peer batches and explicit observation completion. Project observed upload sizes and operation phases, keeping unknown distinct from empty. Update report labels and version the changed replay identity. Keep archived traces inspectable and reject incompatible exact replay. Rebuild in an isolated copy with only the faulty removal logic corrected. Compare source differences and run the original artifact in regression mode. A runtime fault switch would weaken the independence demonstration.

## Risks / Trade-offs

- A second sync changes state. Run it last and describe the verdict as an observable delivery omission, without claiming to know the exact point of deletion.
- A held peer can strand the worker. Exercise cancellation and repeated worker reuse under the existing deadlines.
- A new trace can invalidate stored examples. Retain original evidence and regenerate the demo fixture under the new identity.

## Migration Plan

Establish the native baseline, switch the harness and worker together, then update inspection, coverage, CI and the demo. Validate both builds before promoting the new fixture. To roll back, restore the previous worker, trace reader and matching fixture together and retain both sets of saved evidence.
