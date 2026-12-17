# Everett user manual

[Install the CLI](../README.md#install-from-source) and work from the root of a
trusted Go module. Choose the command that matches your question.

| Goal | Command |
| --- | --- |
| See what Everett can run | `everett discover ./... --format text` |
| Explore the module | `everett fuzz ./... --format text` |
| Focus on one service | `everett fuzz ./cmd/server --format text` |
| Check a rule you wrote | `everett fuzz --test TestByte --format text` |

A package pattern selects **repository mode**. Everett generates the test
harness. A named test selects **workload mode** and must call
`scenario.RunWorkload`. The [SDK guide](scenario-sdk.md) includes a complete
`TestByte` example.

## Read a repository report

Start with `discover`. It reads package metadata and source without executing
initializers or starting services. A discovered route is a candidate. Only
a fuzz run can show whether the application registered it and handled a request.

Everett schedules applications first, then gives ordinary tests and functions
turns in each round. The origin of a finding tells you how to investigate it.

| Origin | What ran | What to check first |
| --- | --- | --- |
| `application` | A simulated client sent traffic to a running service. | Read the request sequence and handler events. |
| `test` | GoSim ran a top-level `TestXxx(*testing.T)` with its usual cleanup and skip behavior. | Check the failing assertion and simulation seed. |
| `component` | A generated harness called a function directly. | Check whether callers allow the generated arguments. |

### HTTP services

Everett recognizes literal `Handle` and `HandleFunc` registrations on the
default or an explicit `http.ServeMux`. It follows imports within the module,
including transitive imports outside the selected pattern. For example,
`./cmd/server` can exercise a handler registered in `internal/routes` without
running that package's standalone tests.

Supported startup calls include `http.ListenAndServe`,
`(*http.Server).ListenAndServe` and `net.Listen("tcp", address)` followed by
`http.Serve` or `Server.Serve`. Loopback addresses and port `0` work inside
the simulation. TLS, framework routers and dynamically computed route
patterns fall outside the current HTTP adapter.

The client varies path values, query parameters and JSON bodies. It tries
boundary values, empty input and malformed data. After a successful create,
it can reuse a scalar ID from the response in overlapping `GET` and `DELETE`
requests for the same resource.

Read **attempted** and **reached** together. If a route shows ten attempts
and zero entries, check middleware and authentication first. A client can
receive a response before the registered handler runs. A plain HTTP 500
is an observation. A recorded handler panic can become a finding even when
`net/http` recovers it. Everett treats `http.ErrAbortHandler` as an intentional abort.

### Direct function calls

Everett starts with zero values, then varies scalars, strings, byte slices,
other slices, structs and pointers of bounded depth. It skips methods,
generic and variadic functions, and signatures that require interfaces,
maps, channels, function values or imported types. Check the gaps in the
report before drawing conclusions about coverage.

## Set the search budget

One invocation of `fuzz` is a campaign. These defaults apply when you omit
the corresponding flags.

| Flag | Repository | Named workload |
| --- | --- | --- |
| `--runs` | 100 worker runs, including confirmations | 5 search runs, plus confirmations |
| `--wall` | 5 minutes of exploration | 5 seconds of search |
| `--seeds` | 1, 2, 3, … independently per target | 1 on each run |

Use `--seeds 1-5,9` to cycle through an explicit sequence. A confirmation
reuses the failing seed and inputs. A repository run needs two remaining
worker runs to confirm a newly observed failure.

```sh
everett fuzz ./cmd/server --runs 30 --wall 2m --seeds 1-5,9 --format text
```

Repository discovery, workspace setup and worker builds share a separate
five-minute budget. Everett builds each package's worker on first use.
If preparation time runs out, ready workers can continue. The report identifies
targets that still need a build. Increasing `--wall` only extends exploration.

### Other fuzz options

| Flag | Default | Purpose |
| --- | --- | --- |
| `--campaign-seed` | `1` | Control input generation and search choices independently of scheduling. |
| `--policy` | `guided` | Select earlier cases for mutation using feedback or choose `uniform` for uniform selection. |
| `--format` | `json` | Use `text` for a short report or `trace` for more detail. |
| `--output` | `.gosim/findings` | Set the evidence directory. |
| `--package` | `.` | Select the package containing `--test`. |
| `--input-seed` | `0` | Set a named workload's fresh input seed. Zero uses the campaign seed. |
| `--fault-profile` | Off | Supply a fault profile for a named workload. |

Use either a package pattern or `--test`. A pattern cannot be combined with
`--package` or `--fault-profile`.

## Inspect and replay a finding

Everett reruns a candidate twice. Matching failures can confirm a panic,
runtime failure, runtime-reported deadlock, failed test or property violation.
Timeouts, harness errors, unexplained worker loss and inconsistent reruns
leave the result incomplete.

Copy the finding path from the report. Keep its companion evidence alongside
it and keep the original module available. Replace the example path below
with your own.

```sh
casefile=.gosim/findings/everett-12345/finding-1.json
everett inspect "$casefile"
everett replay --mode exact "$casefile"
```

Use **exact** before editing. Everett checks the build identity and
reconstructs the case. For repository findings, changes to the source or
generated harness can invalidate replay. Keep reports and build outputs
under `.gosim/` or outside the module.

After fixing the code, run the saved case against the new build.

```sh
everett replay --mode regression "$casefile"
```

Regression replay keeps the original seed and concrete inputs. In a named
workload, keep the property IDs and input requests compatible so the failing
check can still run.

## Run in CI

Progress goes to stderr. Capture the JSON report from stdout and retain the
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
| `node-stop` | Stops a declared machine. | `rt` |
| `node-crash` | Crashes a declared machine. | `rt` |
| `node-restart` | Restarts a declared machine. | `rt` |
| `filesystem-crash` | Applies the pending-state crash mode and crashes the target machine. | `fs` |
| `filesystem-read-only` | Makes a declared machine's filesystem read-only for a bounded interval. | `fs` |
| `filesystem-sync` | Introduces sync failure probabilities (`fail_probability`, `repair_probability`). | `fs` |
| `hook` | Invokes user hooks registered with `AddFaultHook`. | `rt` |

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| A service is blocked at startup | Check configuration and dependencies. Everett does not supply credentials or start external databases. Independent targets can still run. |
| Repository preparation fails | Check for local `replace` directives, which the disposable module does not support. The copy uses Go 1.26.9 and GoSim v0.9.2. Allow Go to download them on first use. |
| A named workload fails to build | Check the GoSim tool dependency, `gosim.json` and C compiler. Run `go mod download all` before switching to `GOPROXY=off`. |
| A finding stays unconfirmed | Check the remaining run budget, worker errors and whether both reruns produced the same failure. |
| Replay rejects a file | Pass the finding JSON, keep its companion file and check whether the original source has changed. |
