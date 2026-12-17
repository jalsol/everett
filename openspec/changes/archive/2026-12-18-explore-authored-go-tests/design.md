# Design

## Context

Package patterns currently select generated repository cases. Named tests enter a separate workload runner. A scenario workload already lives inside a Go test and can run once with local values outside Everett.

## Goals / Non-Goals

**Goals**

Give both forms of test one selection, budget, reporting and replay model. Preserve ordinary test semantics and SDK guidance.

**Non-Goals**

Generating tests, bundling an agent, guessing business rules or adding protocol adapters. Tests own service startup, clients, concurrent actions and assertions.

## Decisions

- Use package and top-level test name as the selection unit. Keep standalone `--test` for existing users and allow it to narrow a pattern. Discover tests statically. Treat a workload as one test even if it reaches the SDK through a helper.
- Run selected tests in isolated simulated workers with SDK support active when present. Detect SDK participation during execution so helper calls receive fuzzed values on the first run. Static call matching would miss wrappers. Keep plain `go test` behavior intact.
- Give runnable tests turns in stable order within the shared budget. Keep input tapes, feedback and mutation parents scoped to each test. Ordinary tests need only simulation choices. Preserve coverage, configured faults and property evidence where applicable.
- Reuse program replay for both kinds. Record an empty input sequence for ordinary tests. Keep protocol details in test code and optional test events. Reject unsupported legacy generated artifacts with guidance to use the original binary.

## Risks / Trade-offs

Repositories without tests lose automatic exploration. Provide a short authoring example usable by developers and agents. A passing ordinary test only covers operations it executes. Report per-test runs and gaps so users can see that boundary.

Roll out mixed discovery and replay before deleting generated harnesses. Retain fixtures for old artifact diagnostics and document the breaking change before release.
