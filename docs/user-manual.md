# Everett user manual

[Install the CLI](../README.md#install-from-source) and work from the root of a
trusted Go module. Choose the command that matches your question.

| Goal | Command |
| --- | --- |
| See what Everett can run | `everett discover ./... --format text` |
| Explore the module | `everett fuzz ./... --format text` |
| Select a test across packages | `everett fuzz ./... --test TestCheckout` |
| Run a single named test in the current package | `everett fuzz --test TestByte` |

Discovery reads package metadata and test declarations without executing code.
Both commands accept an exact top-level test name with a package pattern.
Use `--package ./shop` with standalone `fuzz --test` instead of a positional pattern.
Tests with the same name in different packages have independent histories.

## Read a campaign report

Everett runs ordinary tests and [scenario workloads](scenario-sdk.md) in a
temporary copy of the module. The copy ignores a root `vendor` directory and
resolves dependencies through the module cache or configured proxy. Each test
owns its setup, operations and cleanup.
An HTTP test can start a server and send its own requests. Add the `net` feature
in `gosim.json` when simulated networking is needed. GoSim v0.9.2 rejects
`net/http/httptest` and cannot translate `net/http` on Go 1.26.12.
On Go 1.26.9 you can exercise a handler with an authored response writer.

Check each test's status, run count and reason. A blocked package does not
prevent independent tests from running. A skipped test supplies no evidence
of success. An unattempted test received no turn before a limit. If nothing
matches, add a Go test or have an agent write a workload. A passing campaign
only covers operations exercised by those tests.

## Set the search budget

Package patterns default to 100 search runs and five minutes; the default
budget is raised to the number of discovered tests so the run limit does not
leave tests unattempted. Standalone `--test` defaults to five runs and five
seconds. Set `--runs` and `--wall` to override it. Discovery and worker
preparation share a separate five-minute limit. Tests take turns in stable
order. Two additional confirmation runs reuse the failing seed and decisions
within the wall limit.

```sh
everett fuzz ./... --runs 30 --wall 2m --seeds 1-5,9 --format text
```

Use `--seeds` to cycle through a sequence per test. By default seeds advance
from the campaign seed. Use `--campaign-seed` (default 1) for reproducibility,
`--input-seed` to override the initial SDK input seed and `--policy uniform`
to replace guided parent selection. Each workload has its own mutation corpus.
Use `--format text` or `trace` for human-readable results. JSON is the default.
Use `--output` to change the findings directory.

## Inspect and replay a finding

Everett reruns a candidate twice. Matching failures can confirm a panic,
runtime failure, runtime-reported deadlock, failed test or property violation.
Timeouts, harness errors, unexplained worker loss and inconsistent reruns
leave the result incomplete. A panic whose origin is GoSim's own runtime or
shims is a simulator limitation and also leaves the result incomplete.

Copy the finding path from the report. Keep its companion evidence alongside
it and keep the original module available. Replace the example path below
with your own.

```sh
casefile=.gosim/findings/everett-12345/finding-1.json
everett inspect "$casefile"
everett replay --mode exact "$casefile"
```

Use **exact** before editing. Everett checks the build identity and
reconstructs the case from the authored test. Keep build outputs under
`.gosim/` or outside the module. For historical generated repository cases,
use the Everett version that saved them. Migrate by writing a Go test that
makes the original requests or calls and asserts the expected outcome.

After fixing the code, run the saved case against the new build.

```sh
everett replay --mode regression "$casefile"
```

Regression replay keeps the original seed and concrete inputs. In a named
workload, keep the property IDs and input requests compatible so the failing
check can still run.

## Run in CI

Capture the JSON report from stdout and retain the
findings directory, including companion evidence. Restrict access because
requests and responses can contain sensitive data.

```sh
mkdir -p .gosim
everett fuzz ./... > .gosim/report.json
```

| Exit | Meaning |
| --- | --- |
| `0` | The run completed without a confirmed failure. Review any skipped targets and discovery gaps. |
| `1` | Fuzzing confirmed a failure or replay reproduced a violation. |
| `2` | The command was invalid or incomplete. Check for blocked, incomplete or unattempted targets, missing evidence or incompatible replay. |

A confirmed failure takes precedence over gaps. For example, one confirmed
panic and one blocked service produce exit `1`. If no target ran, expect `2`.

## Environment faults

Use a named workload to inject faults. Enable the required features in
`gosim.json` and save a profile such as this one in `profile.json`.

```json
{
  "version": 1,
  "allow_overlap": false,
  "classes": [
    {
      "class": "network-partition",
      "targets": ["10.0.0.1->10.0.0.2"],
      "rate": 0.2,
      "min_duration_ns": 1000000,
      "max_duration_ns": 5000000
    }
  ]
}
```

For a workload named `TestPeers` with these simulated peers, run
`everett fuzz --test TestPeers --fault-profile profile.json`. Each scheduled
opportunity has a 20% chance of disconnecting the link for 1–5 ms. Declare
node and filesystem targets in `Workload.Nodes`.

| Class | Effect | Required GoSim feature |
| --- | --- | --- |
| `network-delay` | Sets link latency bounds (`min_latency_ns`, `max_latency_ns`, `lambda`). | `net` |
| `network-loss` | Sets link fail and repair probabilities (`fail_probability`, `repair_probability`). | `net` |
| `network-partition` | Partitions a link for a bounded interval. | `net` |
| `node-crash-restart` | Crashes a machine and restarts it after seeded downtime. | `rt` |
| `filesystem-crash-restart` | Samples pending disk changes on crash and restarts the machine. | `fs` |
| `node-stop` | Stops a declared machine. | `rt` |
| `node-crash` | Crashes a declared machine. | `rt` |
| `node-restart` | Restarts a declared machine. | `rt` |
| `filesystem-crash` | Applies the pending-state crash mode and crashes the target machine. | `fs` |
| `filesystem-read-only` | Makes a declared machine's filesystem read-only for a bounded interval. | `fs` |
| `filesystem-sync` | Introduces sync failure probabilities (`fail_probability`, `repair_probability`). | `fs` |
| `hook` | Invokes user hooks registered with `AddFaultHook`. | `rt` |

### Test recovery

Each paired class can fire once per target. Set positive `min_duration_ns`
and `max_duration_ns` bounds or omit both for 20 ms. The controller restarts
on the first 10 ms tick at or after the sampled duration, even while new
injections are paused. A pending pair blocks other scheduled actions on that
target. Ending a workload during downtime or failing to restart makes the run
incomplete.

The [durability example](../examples/durability/README.md) demonstrates a
lost acknowledged write, exact replay and a fix verified by regression replay.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| A service is blocked at startup | Check configuration and dependencies. Everett does not supply credentials or start external databases. Independent targets can still run. |
| A test reads a file from the module | When `fs` is enabled, GoSim starts each machine with an empty simulated filesystem at `/app`; repository files are not copied into it. Tests that read `testdata` or config files report a missing file, not an application defect. Enable `fs` only for workloads that create their own files. |
| A package uses benchmarks or `testing.B` | GoSim v0.9.2 has no `testing.B`, so every test in that package is blocked. |
| A test takes more than two seconds | Each worker run has a two-second wall limit. Longer tests are reported incomplete. |
| A module requires Go 1.27 or later | GoSim v0.9.2 supports Go 1.25 and 1.26 only. Everett exits 2 before running tests. |
| Repository preparation fails | GoSim v0.9.2 uses Go 1.26.9 when allowed by the prepared module, otherwise Go 1.26.12. Allow Go to download them on first use. |
| A named workload fails to build | Check the GoSim tool dependency, `gosim.json` and C compiler. Run `go mod download all` before switching to `GOPROXY=off`. |
| A finding stays unconfirmed | Check the remaining run budget, worker errors and whether both reruns produced the same failure. |
| Replay rejects a file | Pass the finding JSON, keep its companion file and check whether the original source has changed. |

## Automatic crash exploration

```sh
everett fuzz --test TestAutomaticRecovery --crash-points auto \
  --max-crash-points 32 --max-crash-states 64 --runs 33 --format text
```

Use a [recovery-enabled workload](scenario-sdk.md#explore-crash-points-automatically).
One run discovers eligible calls. Each subsequent run reuses the seed and
input decisions to target the next occurrence and enumerate disk images.
After the recorded prefix, spare runs start another discovery. A violation
stops the search for confirmation. Missing points or a divergent execution
prefix make the run incomplete.

By default Everett instruments only the main module. If a storage library
performs the writes, select its module explicitly. For example, if your
workload imports a wrapper around `example.org/storage`, run

```sh
everett fuzz --test TestStorage --crash-points auto --crash-deps example.org/storage
```

Use comma-separated module paths as declared before any Go replacements.
Each selected module must be reachable from the test. Selecting a wrapper
does not select its dependencies. Everett and GoSim are reserved. Everett
copies the selected sources into its temporary workspace and leaves your
checkout and cached module sources unchanged. Only [supported direct calls](scenario-sdk.md#instrumentation-limits)
contribute points. All modules share one discovery budget.

Findings save the selection under `identity.crash_deps`. Run
`everett replay --mode exact "$casefile"` without repeating the flag.
Changed versions, replacement identities or compiled source contents can
invalidate exact replay. Older findings retain local-only behavior.

The default discovery limit is 32 points (1–256). The default image budget
is 64 per point. The default run budget is the point limit plus one. At least
two runs are required. Truncated discovery omits later points. Partial image
coverage applies to one crash only. The report's remaining count covers
recorded points pending in the current discovery.

The finding stores the selected occurrence and ordered source sites under
`program.auto`. Replay automatically rebuilds the instrumentation. Exact
replay checks the whole recorded prefix and recovery evidence. Regression
allows moved source lines but requires the same ordered node names and
operation kinds through the selected occurrence. Repeated calls of the same
kind are matched by order. A change that inserts a different operation before
the target may require a fresh search.
