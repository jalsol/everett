# Tasks

## 1. Selection and isolation

- [x] 1.1 Parse and normalize `--crash-deps` for automatic campaigns. Test invalid modes, malformed lists, duplicates and unchanged defaults.
- [x] 1.2 Resolve selected modules through the full test graph. Test unreachable, reserved and transitive paths.
- [x] 1.3 Prepare private writable copies and relative replacements. Test local replacements, versioned replacements and downloaded modules using a local Go proxy fixture.
- [x] 1.4 Verify resolution after reload and test escaping links, collisions, cleanup and unchanged original and cached files.

## 2. Instrumentation and replay

- [x] 2.1 Separate traversal from rewrite eligibility. Test mixed local and external sites, shared test variants, unsupported methods and unselected intermediaries.
- [x] 2.2 Persist optional selection and resolved identities. Share preparation with replay and test legacy artifacts.
- [x] 2.3 Check exact identity across roots and reject version and same-version source drift. Test incomplete regression evidence for missing prefixes.

## 3. End-to-end verification

- [x] 3.1 Recreate the two-module fixture on stock GoSim with no application mutations. Verify the local-only control and independent Write, Sync and Rename targets.
- [x] 3.2 Confirm a deliberate recovery violation after Rename and replay it twice in fresh workspaces. Compare digests, ordered sites, target, state evaluations and checksum.
- [x] 3.3 Exercise point and state truncation and recovery-node filtering. Run the existing automatic exploration and replay suites.
- [x] 3.4 Document CLI examples, selection boundaries, replay behavior and unsupported operations in the user manual and scenario SDK guide.
