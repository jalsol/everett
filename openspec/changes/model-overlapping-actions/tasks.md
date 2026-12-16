# Tasks

## 1. Coordinate operations inside the simulation

- [x] 1.1 Confirm the replay gate passed, then add the action registry and operation handles. Verify Start returns before completion, cancellation is distinct from termination and Join reports the terminal result.
- [x] 1.2 Add passive events, checkpoint occurrences, Await and Release. Exercise late waiters, repeated milestones, double release and completion with holds disabled.
- [x] 1.3 Implement virtual-time waiting and bounded teardown. Test a coordinator wait cycle, an unexplained timeout and cleanup with pending holds, checking distinct results and no leaked work.
- [x] 1.4 Add graceful and crash restart paths with epoch-scoped identities. Confirm an old completion cannot unblock a new operation and committed obligations survive device restart.
- [ ] 1.5 Record explicit causal edges and document each command with a runnable example. Verify equal timestamps alone generate no causal edge.

## 2. Observe and evaluate guarantees

- [ ] 2.1 Add immutable event capture, revisioned component snapshots and coordinated reads. Verify mixed revisions and missing evidence return inconclusive results.
- [ ] 2.2 Implement safety, reachability and historical checks with trigger evidence. Test a queue limit, a missing recovery milestone and durable record loss across restart.
- [ ] 2.3 Implement bounded eventual checks with documented eligibility and boundary order. Test completion at the deadline, loss of eligibility, expiry and an interrupted campaign.
- [ ] 2.4 Document the minimal SDK declarations and run an example showing a satisfied check, a violation and an unexercised trigger.

## 3. Demonstrate the collector overlap

- [ ] 3.1 Create a test-only peer, batch hold outside the queue lock and independent committed-record ledger. Verify acknowledgements remove obligations only for the named batch.
- [ ] 3.2 Run both hand-authored orderings on clean and faulty fixtures. Assert exactly one of the four combinations loses B and check the artifact identifies the violated guarantee.
- [ ] 3.3 Verify exact replay for the overlapping case and compare with a passive rerun. Record whether the failure depends on the hold and verify the full controlled history remains available.
