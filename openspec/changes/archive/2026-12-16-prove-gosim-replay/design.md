# Design

## Context

This repository starts with plans only. The original feasibility question is whether changing the suffix of a scenario can disturb its earlier execution. See [proposal](proposal.md) and [replay contract](specs/scenario-replay/spec.md).

## Goals / Non-Goals

Prove a narrow path from a native Go test through an unmodified worker to a verified artifact. Scope the first experiment to one simulated collector with two legal continuations. Exact replay applies only within a fixed build. No transparent process snapshots or real device timing claims.

## Decisions

### Test the adapter before choosing a permanent backend

Start on Linux amd64 with a separately pinned stable Go 1.26 patch and [neria-cloud/gosim at 64ac3b2](https://github.com/neria-cloud/gosim/tree/64ac3b2a20806bb4f9470232e12fabdfd5d13852). Its [support matrix](https://github.com/neria-cloud/gosim/blob/64ac3b2a20806bb4f9470232e12fabdfd5d13852/docs/features.md) documents seeded scheduling and channel coordination, but lacks public scheduler stepping. The development host uses Go 1.27.5. Record the working patch, module revision and features in the repository and leave the host default intact. Use runtime simulation first, then add modeled storage when the fixture needs it.

Use a native Go test to call [metatesting](https://github.com/neria-cloud/gosim/blob/64ac3b2a20806bb4f9470232e12fabdfd5d13852/metatesting/metatest.go) against a prebuilt worker. Keep testing.T inside the test driver. A future CLI can invoke that driver as a subprocess. This avoids synthesizing a testing.T or binding directly to private runtime hooks.

### Define an input and evidence envelope

Send bounded, versioned JSON in one reserved ExtraEnv entry. Validate syntax, schema, allowed actions and size before launch. Use only synthetic values. Separate immutable fixture config from the ordered decision list. Do not log or iterate over future choices inside the application. Read each decision at its boundary so the controller can change a suffix without changing earlier application logic.

Capture worker records in LogOutput under a reserved event tag with sequence numbers and a terminal record. Reject malformed, missing, duplicate or reordered frames. Keep volatile host metadata outside comparison. Record build digest, replay revision, toolchain, target, enabled features, test ID, initial fixture digest, simulation seed, trace settings and checksums. Keep the fixture or its immutable local reference with the artifact.

### Distinguish three comparisons

| Question | Evidence |
| --- | --- |
| Did the same run repeat? | Same identity, complete semantic trace, verdicts and worker checksum |
| Did two runs share an observed past? | Same initial identity and ordered evidence through the boundary immediately before the changed choice |
| Does the fix hold? | Compatible scenario input, new observations and freshly evaluated guarantees |

Hash canonical records incrementally. Sort sets of available choices, preserve event order and use virtual time relative to the fixture start. Keep the records for a first-difference report. Neither an abstract state fingerprint nor a final checksum establishes shared history.

## Risks / Trade-offs

- Suffix parsing or logging can affect scheduling → vary suffix size and content and compare every earlier boundary, including a fresh worker.
- A worker can stall → use a virtual deadline plus a native process watchdog, then discard the worker and mark the run incomplete.
- Restarting from zero costs time → measure the same prefix at depths 1, 10 and 100. Defer snapshots until the measurements justify them.

## Migration Plan

Gate the next change on 100 matching exact reruns, successful sibling verification, rejection of deliberate drift and a cross-build regression check. If a gate fails, retain a minimal reproducer and revise the adapter or downgrade the advertised guarantee before proceeding. No production migration is involved.
