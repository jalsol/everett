# Tasks

## 1. Explore valid branches

- [x] 1.1 Use the verified overlap fixture to expose prefix discovery. Check that a frontier stop returns stable enabled choices before cleanup, and unavailable choices identify the first invalid decision.
- [x] 1.2 Implement bounded generated continuations with separate campaign and simulation seeds. Verify replay consumes the recorded suffix even after the policy changes.
- [x] 1.3 Retain parent-linked histories and per-boundary evidence. Test rejection of false siblings, retention of two incoming histories and deterministic results at a fixed work budget.
- [ ] 1.4 Document and exercise run, depth and wall-time limits. Verify exhaustion reports remaining choices and never marks an unfinished campaign exhaustive.

## 2. Use observed behavior to guide selection

- [ ] 2.1 Index declared queue, lifecycle and concurrency projections. Verify equivalent IDs collapse into the same bucket while a held operation and distinct incoming transitions remain visible.
- [ ] 2.2 Implement uniform and guided policies with seeded sampling and stable ties. Validate branch order on a small fixed graph, including a low-priority branch reached through random sampling.
- [ ] 2.3 Start with an empty corpus and the bounded two-order workload, supplying no failing history. Confirm both orderings are discovered and only the faulty overlapping case violates preservation.
- [ ] 2.4 Publish paired baseline and guided benchmark results for fixed-run and equal-time budgets. Include misses, first detection time, distinct reproduced defects, clean-control false positives, coverage and replay cost.

## 3. Produce a regression fixture

- [ ] 3.1 Confirm candidate failures by semantic comparison and two exact reruns. Verify a divergent rerun is retained as diagnostic evidence rather than a confirmed finding.
- [ ] 3.2 Implement bounded dependency-aware history reduction. Test removal of redundant actions, a missing prerequisite, a different violation and attempt exhaustion. Check that the original and shortest verified result both survive.
- [ ] 3.3 Implement explore, inspect and replay with versioned summaries. Verify inspect runs without a worker, exact mode rejects another build and regression mode passes on the corrected collector with its trigger exercised.
- [ ] 3.4 Document a local demo and CI invocation and run them from a clean checkout. Check exit codes 0, 1 and 2 for the corrected, faulty and incomplete cases, including a passing novel transition.
- [ ] 3.5 Wire a small reviewed regression corpus into change testing and a separately bounded discovery job. Verify the regression job replays only synthetic fixtures and the longer job retains actionable failure evidence.
