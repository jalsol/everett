# Design

## Context

cmd/everett currently rejects positional fuzz arguments. internal/replay/program_native.go resolves one package, checks simulator opt-in and looks up a named test. The in-flight fuzz-normal-programs change gives the workload control over call order and treats lost workers as incomplete. Keep those rules for explicit tests. Repository mode generates the caller and needs positive evidence to attribute failures.

## Goals / Non-Goals

Prove the full path from an unmodified HTTP module to a replayable application finding first. Limit discovery to the active module and build tags. Defer provisioning, credentials, arbitrary interfaces, dynamic router inference and exhaustive coverage.

## Decisions

1. **Select before building.** Parse one positional pattern with flags on either side. Reject mixed explicit selectors. Use read-only Go package listing with per-package diagnostics, then typed syntax for standard registrations, Test signatures and top-level functions. Sort by import path, kind and symbol or route. Static preview avoids startup side effects. Runtime observations refine only campaign results.

2. **Build in a private module copy.** Preserve import paths, fixtures and embedded assets. Exclude output directories and reject escaping links or unsupported local replacements with diagnostics. Pin matching Everett and GoSim dependencies and generate required feature configuration before compilation (runtime and network for HTTP, filesystem where supported). Keep caches outside source, isolate build failures by package and clean on cancellation. Avoid host subprocess execution of the app because it would bypass scheduling and network isolation.

3. **Drive main through a generated same-package test.** Start main on a fresh simulated machine and a client on another. Instrument supported listener creation in the copy to publish the bound address and readiness. Wrap standard registrations to record handler entry and capture then rethrow unexpected panics before net/http recovers them. Exclude deliberate http.ErrAbortHandler. Record early exit, unsupported operations and readiness deadline separately. End each case by stopping its machine and cancelling clients. Verify this lifecycle on a minimal service before extending generation.

4. **Generate bounded traffic.** Seed literal ServeMux routes, query keys and simple JSON tags with valid and invalid examples. Follow a successful create with matching resource paths using a scalar id from that case. Start paired clients behind a shared barrier. Record resolved requests, order, groups and seed. Mutate choices using existing coverage guidance within each target so unrelated packages do not compete on coverage totals.

5. **Keep fallback independent.** Run ordinary tests through GoSim's test runner with structured test outcomes to preserve testing.T semantics. Generate direct calls for non-generic free functions with scalar, string, byte slice, simple slice, struct and bounded acyclic pointer inputs. Include zero and boundary seeds, cap depth and length, skip unsupported types. Avoid inventing receivers or dependency implementations. Use application-first rounds with reserved turns for tests and components, redistributing blocked turns. Share campaign limits including confirmation, cap startup per target and mark unconfirmed results when time runs out.

6. **Persist evidence outside the copy.** Extend the existing .gosim/findings format with a versioned target descriptor, generator version, normalized harness digest, build identity, simulator settings, concrete case and seed. Regenerate from trusted local templates and verify hashes before exact replay. Never execute embedded source from evidence. Compare origin, target, failure class and stable application frame or assertion across two reruns. Require structured failure evidence or attributable runtime diagnostics. A missing worker record alone remains incomplete. Aggregate text and JSON from one result model with confirmed findings taking exit precedence.

## Risks / Trade-offs

- Instrumentation changes timing. Keep probes minimal and include them in replay identity.
- Cold builds can consume the budget. Report preparation separately and expose unattempted targets. Benchmark cold and warm runs before tuning defaults.
- Direct calls can violate preconditions. Preserve component labels even when the same package is reachable by HTTP.
- Generated requests and fixtures can contain sensitive data. Restrict evidence permissions, avoid dumping bodies in summaries and document that simulation is for trusted repositories.

## Migration Plan

Add positional dispatch alongside the named-test path. Retain legacy evidence readers and regression checks. Roll back by disabling repository dispatch while preserving readers for recorded cases. No project migration is required.
