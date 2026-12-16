# Design

## Context

Depends on [verified replay](../2026-12-16-prove-gosim-replay/proposal.md). The collector can lose a record if completion of an older batch clears the entire queue. This fixture exercises the [operation contract](specs/async-scenarios/spec.md) and [property contract](specs/property-evaluation/spec.md) with the same history.

## Goals / Non-Goals

Allow deliberate overlap while developers continue using ordinary Go concurrency. Limit pauses to named test boundaries. The coordinator neither controls runnable goroutines nor infers a total causal order from timestamps.

## Decisions

### Keep orchestration alive across device restarts

Run a coordinator in the simulation outside the restartable collector machine. Test adapters emit immutable events carrying machine, epoch, operation ID, milestone, occurrence and local sequence. Assign IDs from the scenario rather than process addresses. Retain monitor state outside the device. A crash interrupts outstanding handles. An acknowledged durable commit remains an obligation across epochs.

The SDK registers actions and availability predicates, observations and named properties. A single coordinator owns handle transitions and evidence ordering. Start registers the handle and launches work. Await reads the milestone journal before waiting. Join reads terminal status. Cancel requests shutdown. Release consumes exactly one known hold. Observe captures evidence at the declared consistency level. AdvanceTime waits on a virtual timer while other work progresses. Restart specifies graceful or crash behavior. Bound every wait and release holds during teardown.

### Prefer passive evidence, add holds only for selected runs

Use a test-only batch adapter with a channel handshake after the batch copy and outside the queue lock. Passive events need no release. For a hold, register its release channel before announcing readiness. This avoids a lost wakeup when the runner acts immediately. Record start-to-event, checkpoint-to-release and completion-to-join edges. Equal timestamps alone add no edges.

### Use a small independent monitor

Keep a set of durable record IDs and subtract only IDs acknowledged for the exact batch by a simulated peer. Compare against a consistent queue snapshot after local completion or recovery. The monitor never asks the collector which records it believes it should retain.

| History | Correct queue | Faulty queue that clears everything on sync |
| --- | --- | --- |
| Prepare A, complete sync, commit B | B | B |
| Prepare A, commit B, complete sync | B | Empty |

Use event evidence for local checks and revisioned snapshots for component checks. Require explicit coordinated evidence for cross-component assertions. Evaluate liveness in virtual time, inclusive of events at the deadline under a documented boundary order. If the prerequisite ceases to hold, close that window as ineligible and open a new window on the next trigger. Report outstanding obligations on teardown.

## Risks / Trade-offs

- A synthetic hold can cause the stall → detect coordinator wait cycles, distinguish withheld releases from application waits and report unproven stalls as inconclusive.
- A checkpoint can perturb scheduling → repeat with holds disabled and disclose whether the same failure is observable. Retain the coordinated history even if the passive attempt misses it.
- Simulated storage has limited fidelity → keep power-loss observations scoped to the modeled filesystem. Test real durability separately when hardware exists.

## Migration Plan

Add the fixture and adapter to the replay harness. Keep prior replay fixtures readable within their version. If coordination corrupts replay, disable the optional holds and diagnose the first mismatched boundary before enabling search.
