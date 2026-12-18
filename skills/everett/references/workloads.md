# From contract to test

Work from a trusted Go module with a current Everett CLI. Check installation
with `command -v everett`. Discovery reads source without starting services.
Use the same package pattern for discovery and fuzzing. An exact top-level
test name can match several packages, so narrow the pattern when necessary.

- If a test already covers the guarantee, vary its schedule first. Ordinary
  tests require no SDK. Use native assertions, including those in cleanup.
- For a gap, write a top-level TestXxx in a _test.go file. Exercise real
  exported operations and use a separate model, conservation rule or observable
  postcondition. Respect ownership, valid arguments and allowed error outcomes.
- For a sequence, keep a small set of live objects and choose operations
  valid in the current state. Use returned identifiers. Check intermediate
  outcomes as well as the final state. Avoid mirroring the implementation.
- For races, arrange the required starting state, then let goroutines overlap.
  Synchronize prerequisites with observable events or barriers. Sleeping
  alone does not prove another goroutine reached a state. Bound waits, cancel
  outstanding work, join goroutines and release acquired resources. A deadline
  alone is weak evidence of a progress bug. Establish that progress was owed,
  rule out scheduler delay and show what stopped it.

Run the selected test with plain Go first. If it fails, inspect whether the
test itself is valid. A legitimate native failure is useful evidence too.

## SDK decisions

Keep the module's compatible SDK version. If absent and dependency edits
are in scope, see [example](example.md). Use scenario.RunWorkload with a
stable catalog of IDs and kinds. Draw choices in a deterministic order
before dispatching concurrent operations. Native defaults are the inclusive
lower bound for w.Int, first option for w.Choice and empty input for w.Bytes.
Keep bounds small and the default path meaningful.

Use Always for required invariants and AlwaysOrUnreachable for optional
paths. Unreachable rejects a true observation. Reachable and Sometimes need
at least one true observation across the campaign. Record failures as well
as successes. Use the matching method and declared ID. Return setup errors
as errors and record contract violations as checks. Avoid early returns
that silently bypass required checks.

Use w.SetupComplete() after setup, w.Event for significant transitions and
w.Coverage for finite state labels. For example, mark a saturated queue and
use w.GuidanceNumber("depth", float64(depth), scenario.Higher) to prefer
deeper queues. Check capacity independently of that guidance.

## Compatibility

Everett prepares a disposable GoSim copy. Keep findings outside build inputs.
Enable rt and, when necessary, net or fs in the module's gosim.json while
preserving existing settings. Only make configuration edits within scope.
GoSim models a subset of Linux operations. Raw syscalls, native dependencies
and some standard packages can block translation. GoSim v0.9.2 rejects
net/http/httptest and can reject net/http on Go 1.26.12. Check actual build
diagnostics. GoSim v0.9.2 supports Go 1.25 and 1.26; a module requiring Go
1.27 exits 2. A package containing benchmarks or `testing.B` is blocked. With
`fs` enabled, the simulated filesystem starts empty at `/app`, so tests that
read repository files report a missing file. Panics from GoSim's own runtime
or shims are reported incomplete, not confirmed. Never substitute host
services or a successful mock to conceal a blocked path. If a smaller
supported component is worth testing, label the narrower claim explicitly.
