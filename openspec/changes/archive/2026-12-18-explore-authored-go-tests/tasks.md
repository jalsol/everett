## 1. Test selection

- [x] 1.1 Unify discover and fuzz selection for package-qualified tests. Test static discovery, duplicate names across packages, standalone and combined --test, and empty selections.
- [x] 1.2 Exercise disposable preparation in SDK-free and mixed modules, including cancellation and unchanged project metadata.

## 2. Campaign execution

- [x] 2.1 Run both test kinds in isolated workers. Verify ordinary assertions, cleanup, skips, SDK calls through helpers and plain go test fallback.
- [x] 2.2 Share budgets across tests with stable scheduling and independent input histories. Test seed variation, guidance, faults, blocked packages and exhaustion.
- [x] 2.3 Verify confirmation reruns, per-test evidence, incomplete results and exit codes in text and machine-readable reports.

## 3. Replay and removal

- [x] 3.1 Verify exact replay after cleanup and regression replay for both kinds, including empty tapes and changed builds.
- [x] 3.2 Add legacy artifact diagnostics and remove automatic service discovery, request planning, function invocation, generated case formats and related reporting.
- [x] 3.3 Test that a service without tests receives no traffic and that an authored HTTP test still runs and replays.

## 4. Migration and verification

- [x] 4.1 Replace test-free quickstarts with an ordinary test and an agent-authorable SDK example. Document target selection, empty results and replay of historical findings.
- [x] 4.2 Run the full Go suite and exercise the documented mixed campaign, confirmation and replay commands in a clean module.
