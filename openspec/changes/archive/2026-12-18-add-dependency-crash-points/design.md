# Design

## Context

The typed visitor stops at non-main modules. The existing machine-local hooks already handle calls from copied dependency code. A local replacement fixture reproduced a Rename finding twice under GoSim v0.9.2 with matching digests. Downloaded and transitive modules still need coverage.

## Goals / Non-Goals

Cover selected direct and transitive modules with one ordered trace and the existing supervisor. Keep GoSim, its toolchain integration and the hook protocol unchanged. Defer blanket selection, vendor-specific resolution, new mutation APIs, raw syscalls, mmap and cgo interception.

## Decisions

1. Normalize the explicit list by sorting and deduplicating module paths. Select by original module identity before replacement. Explicit selection limits copying and schedule changes.
2. Share preparation between campaigns and replay. After normal module rewriting and tidy, walk the target test graph through unselected intermediaries. Resolve effective sources including local and versioned replacements. Exclude standard library and runtime infrastructure. Fail clearly on unsupported layouts.
3. Copy complete selected modules into deterministic, collision-checked subdirectories under a private workspace directory. Use writable independent files, reject escaping links and avoid recursive copies. Replace the effective mapping in the prepared main go.mod with a relative path. This uses normal Go resolution without requiring overlay propagation through GoSim.
4. Reload and verify selected package roots before rewriting. Separate traversal from edit eligibility, deduplicate shared test files and check real paths against the specific copy. Reuse typed callee wrapping. Keep local sites stable and qualify external sites by original module path and module-relative file, line and column.
5. Store optional normalized selection and resolved module identities in automatic artifact metadata. Re-resolve from the current project for replay. Compare versions and effective replacements in exact mode and rely on existing normalized source hashes for compiled contents. Exclude temporary absolute paths. Preserve regression prefix checks and existing point and state limits.

## Risks / Trade-offs

A second load and copies add preparation cost. Skip them for empty selection and clean up on every exit. Verify source hash coverage for downloaded modules and detect drift even at a fixed version. Wrapping adds scheduling boundaries and retains the existing limitations of direct calls.

## Migration Plan

No migration is needed for existing artifacts. Omit the new option to retain local-only behavior.
