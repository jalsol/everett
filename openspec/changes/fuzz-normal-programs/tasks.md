# Tasks

## 1. Workload SDK and local fallback

- [x] 1.1 Add the public workload entry point and context to `scenario`, declaring property catalogs and exposing input requests, assertion kinds, lifecycle events, setup markers, coverage points, guidance values and fault pause/resume controls. Verify with `go test ./scenario` tests for API validation and all five assertion kinds.
- [x] 1.2 Implement the platform and local handlers behind the workload context. The platform handler reads the worker request and writes one bounded marked response; the local handler runs the workload once under ordinary `go test` and maps assertion failures to test failures. Verify a workload passes plain `go test` without Everett and returns the same evidence through the platform handler.
- [x] 1.3 Implement the ordered input-decision tape with typed integer, choice and byte requests, bootstrap tail generation for search runs, strict consumption for replay runs and environment seed independence. Verify tests cover record/replay equality, bounded mutation, sequence-length changes and tape exhaustion.
- [x] 1.4 Extend `internal/testprotocol` with the versioned workload request and response, input decisions, property catalog, verdict evaluations, lifecycle/coverage/guidance evidence and fault profile. Verify invalid versions, missing fields and oversized or truncated frames are rejected before execution.

## 2. Simulated external worker and fuzz command

- [x] 2.1 Generalize the GoSim worker build and lookup path for an external Go test package. Validate the module's GoSim tool dependency and configuration, resolve the package and test, and return actionable setup errors. Verify against a temporary external module that imports a standard-library-only product package.
- [x] 2.2 Run a selected test once per simulation seed in a fresh GoSim worker, pass the workload request through the bounded environment value, capture the marked response and record build, toolchain, features, seed and replay identity. Verify same-seed runs reproduce schedule and evidence, different seeds can vary scheduling, and a timeout or missing final frame is incomplete rather than a violation.
- [x] 2.3 Add the `everett fuzz` command with test/package selection, seed range, run and wall budgets, output directory and report format options. Verify CLI argument validation and a small campaign through `cmd/everett` tests.
- [x] 2.4 Document the new command and the workload module's GoSim setup in `docs/user-manual.md` and the relevant example documentation. Verify the documented setup and command work from a clean temporary module.

## 3. Environment faults

- [x] 3.1 Add the versioned fault profile to workload requests, campaign options and validation. Reject unknown classes and classes unsupported by the worker's enabled simulation features before running the workload, and record the resolved profile and actual injections. Verify profile-validation and unsupported-feature tests.
- [x] 3.2 Implement the simulated fault controller for network link latency/loss and partitions, node stop/crash/restart for declared machines, and filesystem crash, read-only and sync behavior. Derive timing and selection from the simulation seed and profile digest and record each injection's target and virtual interval. Verify repeated-seed fault histories match and exercised faults affect the program as configured.
- [x] 3.3 Implement fault pause/resume, reporting of faults still active during a pause, and user-defined Go fault hooks with error/panic classification as incomplete. Verify pause evidence, hook invocation records and hook-failure tests.
- [x] 3.4 Document fault classes, profile fields, supported limits and how unsupported classes are rejected. Verify the documentation names the simulator requirements for node and filesystem faults.

## 4. Assertion evaluation and campaign semantics

- [x] 4.1 Evaluate all five assertion kinds across a program campaign: Always and AlwaysOrUnreachable on every evaluation, Sometimes and Reachable after at least one satisfying evaluation, and Unreachable when reached. Verify tests for a failing Always in one run, an unsatisfied Sometimes, a reached Unreachable and a campaign cut short before a decision.
- [x] 4.2 Enforce the declared property catalog: report every declared property including unevaluated ones, keep unexercised required properties incomplete, and reject duplicate or conflicting declarations. Verify catalog, unevaluated-property and declaration-conflict tests.
- [x] 4.3 Document the assertion vocabulary, campaign aggregation and catalog requirements in the SDK documentation, and verify the documented example matches the implemented API.

## 5. Search, findings and replay

- [x] 5.1 Add a program campaign engine that retains a corpus of runs, selects parents, mutates recorded input tapes, varies environment seeds and fault schedules, and prioritizes runs using declared coverage points and guidance while respecting campaign and simulation seeds, runs and wall limits. Verify deterministic fixed-budget campaigns, evidence-based prioritization and an exhausted budget reporting remaining work.
- [x] 5.2 Retain confirmed program findings with a versioned artifact section containing test/build/simulator identity, seed, input tape, fault profile and injections, catalog, evidence, verdicts and checksum. Rerun a candidate twice before confirmation and make `inspect` display the program fields. Verify finding creation, confirmation, inspection and invalid/oversized artifact tests.
- [x] 5.3 Implement exact and regression replay for program artifacts, comparing identity, seed, inputs, faults, trace and verdicts as specified, while allowing a changed build only in regression mode. Verify exact reproduction of a violation, regression after a fix, and rejection of truncated or mismatched runs.
- [x] 5.4 Apply the versioned summary and exit-code contract to program campaigns and findings, including required properties, confirmed violations and incomplete results. Verify CLI integration tests for exit codes 0, 1 and 2 and the printed replay command.
- [x] 5.5 Document program findings, inspection, replay modes and CI use. Verify the documented commands against a retained program artifact.
- [x] 5.6 Sample fresh input candidates while no novelty evidence exists, count property violations as evidence, and reserve periodic fresh candidates while mutating the corpus. Verify with campaign tests for fresh seeds and violation-guided selection.

## 6. Example and end-to-end verification

- [x] 6.1 Update the standalone example repository to use a normal program workload and replace the action-order harness with the workload API and documented `everett fuzz` setup. Verify plain `go test`, a confirmed violation with a replay command, and a fixed-build regression.
- [x] 6.2 Update the Everett README and user manual to present normal-program fuzzing as the only workflow and remove action-order and collector documentation. Verify every documented command and link against the updated example.
- [x] 6.3 Add an end-to-end test using a temporary external module that exercises native fallback, a simulated violation, exact replay and a regression-mode fix, plus a deterministic campaign with a fixed budget. Verify the test runs from the repository test command without requiring a published Everett release.
- [x] 6.4 Remove the action-order SDK, collector demonstration, explore command, scenario discovery/replay support, related tests, specs and CI, and verify the remaining program workflow tests pass.
