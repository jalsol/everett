# Tasks

## 1. Establish the local experiment

- [x] 1.1 Create the Go module, pin the reviewed GoSim revision and a compatible Go 1.26 patch locally, then verify the selected versions and build a runtime-only test worker on Linux.
- [x] 1.2 Add a synthetic collector with two legal continuations and one named preservation check. Run both continuations offline and assert that they share an initial observation and reach distinct final states.
- [ ] 1.3 Document the worker build and native test commands, then reproduce one run from a clean checkout with the pins and no global compiler changes.

## 2. Transport decisions and capture evidence

- [ ] 2.1 Define the versioned fixture, decision and evidence records. Round-trip a canonical artifact and reject unknown actions, unsupported versions and over-limit histories before launch.
- [ ] 2.2 Implement the native test adapter with per-run input and structured result decoding. Confirm a reused worker receives only the current fixture and reject malformed, repeated and missing terminal records.
- [ ] 2.3 Bound worker time and output, document the configured limits and verify a stalled fixture is reported incomplete and discarded before the next run.
- [ ] 2.4 Implement prefix fingerprints and first-difference reports. Test sorted choice sets, reordered events, missing observations and different suffixes of unequal length.

## 3. Decide whether replay is reliable enough

- [ ] 3.1 Separate exact and regression comparison modes. Test a changed checksum, a missing checksum, a changed build and a corrected fixture whose previously failing trigger still runs.
- [ ] 3.2 Run the reference case 100 times across fresh and reused workers interleaved with other seeds. Save the identity, trace and checksum comparison counts and require 100 exact matches.
- [ ] 3.3 Replay paired histories through the chosen fork and verify a deliberately changed earlier observation is rejected at its first divergent boundary even when final states match.
- [ ] 3.4 Measure reconstruction cost at depths 1, 10 and 100. Publish the matrix, limitations and a go or no-go decision linked to the preceding results. Preserve a minimal reproducer for any failed gate.
