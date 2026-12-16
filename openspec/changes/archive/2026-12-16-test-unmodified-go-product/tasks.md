# Tasks

## 1. Independent collector

- [x] 1.1 Extract the product package with the original queue clear and document acceptance, full sync and peer acknowledgment semantics. Verify ordinary and empty sync with native tests using a simple peer.
- [x] 1.2 Add an isolation check that builds and tests the package offline in a temporary Go module. Verify its production dependency list excludes Everett and GoSim and its source has no simulation variants.

## 2. External harness

- [x] 2.1 Move runner registration and operation evidence into the harness. Test that only successful collection calls record acceptance and that no private product access is required.
- [x] 2.2 Implement the controlled peer and document the acknowledgment boundary in the example. Test immutable batch capture, both completion orders, disabled holds and cancellation while held.
- [x] 2.3 Implement the terminal full sync and independent check. Test missing B, observed B, a successful empty window, incomplete observation, timeout and failed sync. Verify no probe runs at a frontier.

## 3. Discovery and reporting

- [x] 3.1 Update the overlap worker and replay identity. Verify the worker uses the native baseline source, reuses workers safely after held frontiers and rejects incompatible exact replay while retaining historical inspection.
- [x] 3.2 Update coverage, CLI output and the user manual to distinguish peer observations from expectations. Test unknown versus empty uploads and verify inspection names B with supporting evidence.
- [x] 3.3 Update the demo and its README. Run `python3 examples/collector/run.py` from the repository root or the documented equivalent and verify unscripted discovery retains both orders under a verified prefix with only the overlap failing. Confirm exact replay matches the trace, verdict and checksum.

## 4. Product-only correction

- [x] 4.1 Prepare a reproducible corrected build in an isolated copy. Verify the source diff only changes acknowledged record removal and native tests still pass.
- [x] 4.2 Update the regression fixture and CI script. Verify exact mode rejects the changed build, regression mode observes B and passes with the original decisions, and the saved failure remains intact. Document and run the two-build procedure in the user manual.
