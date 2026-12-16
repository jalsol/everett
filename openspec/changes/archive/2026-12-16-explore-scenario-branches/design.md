# Design

## Context

Depends on [replay](../2026-12-16-prove-gosim-replay/proposal.md) and [overlap controls](../2026-12-16-model-overlapping-actions/proposal.md). The first result worth shipping is a developer finding the dropped record from a set of supported operations, reducing that finding and verifying a fix.

## Goals / Non-Goals

Support a local developer workflow and repeatable CI. Measure discovery under equal budgets. Defer MCTS, hard pruning of concurrent histories, AI, firmware testing and full fleet simulation until the baseline gives evidence for them.

## Decisions

### Run a sequential native controller first

The controller invokes the test driver from the first plan. A discovery run executes a known prefix, records a sorted set of legal choices at the next boundary, marks a frontier stop and cleans up. Exclude cleanup events from prefix evidence. An exploratory run can extend the prefix with a bounded series of choices using a separate deterministic policy seed. Save all resulting decisions for exact replay. Final verification replays the concrete decisions twice under identical exact-mode settings, comparing the discovery result semantically to the first replay.

### Keep histories and projections separate

Store parent-linked concrete histories with operation IDs, input values and per-boundary evidence. Index queue-depth buckets, lifecycle and active operation phases in separate graphs. Count incoming edges by source, action and destination. Two histories with an identical projected node can have different outstanding work. Keep both as candidates.

Begin with a uniform random baseline. For guided selection, cycle four selections of least-visited projected transitions with one random frontier selection. Prefer new property triggers on ties, then lower decision depth, then stable lexical IDs. Treat untried actions as zero visits. Record policy version and seeds. This provisional rule is easy to test and avoids unstable wall-clock scores. Stop at the first configured bound. The controller reports elapsed time separately from deterministic work counts.

### Preserve a verified witness

Try removing chunks of decisions and their dependent operations, then individual decisions, retaining stable IDs. Check legality and replay each candidate, accepting only a repeat of the same property, trigger and affected record. Retain the original, the smallest verified candidate found and the budget spent. Dropped observations or timeouts cannot qualify as reductions.

### Keep CI feedback small

Use `everett explore`, `everett inspect` and `everett replay` with explicit exact and regression modes. Inspect reads data only. Use exit 0 for satisfied requirements, 1 for a reproduced violation and 2 for invalid or incomplete evaluation. A confirmed violation takes precedence over incomplete checks in an otherwise valid report. Malformed evidence invalidates the run. Run checked-in regression histories on each change and longer discovery campaigns separately. Keep generated corpora local by default.

## Risks / Trade-offs

- Large suffixes and long prefixes cost time → compare random and guided strategies on identical fixture builds, with paired campaign seeds, matched wall-clock and fixed-run trials. Include replay and reduction cost separately.
- A high coverage score can conceal missed failures → report distinct seeded defects reproduced per compute budget, discovery latency including misses, and clean-control false positives. Report coverage as supporting evidence.
- A projection can conceal a causal dependency → never prune solely by observed state equality. Keep the random baseline available.

## Migration Plan

Expose exploration after the hand-authored pair of overlap histories passes. Validate the automatic demo with a clean corpus. Promote only reviewed synthetic regression fixtures. If guidance underperforms, retain the baseline and reports while revisiting selection.
