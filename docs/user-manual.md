# Test a Go package with Everett

## Fuzz an ordinary Go program

Use Linux amd64 with Go and a C compiler. Start in an empty directory.
This example checks whether converting an integer to a byte preserves it.

```sh
export GOTOOLCHAIN=go1.26.12 GOWORK=off
go mod init example.com/bytecheck
version=v0.2.0
go get github.com/jalsol/everett/scenario@"$version"
go get -tool github.com/neria-cloud/gosim/cmd/gosim@v0.9.2
GOBIN="$PWD/.gosim/bin" go install github.com/jalsol/everett/cmd/everett@"$version"
echo '{"schema":2,"features":["rt"],"simulation_os":"linux"}' > gosim.json
cat > byte_test.go <<'GO'
package bytecheck

import (
    "context"
    "testing"

    "github.com/jalsol/everett/scenario"
)

func TestByte(t *testing.T) {
    scenario.RunWorkload(t, scenario.Workload{
        Properties: []scenario.Property{{ID: "round-trip", Kind: scenario.Always}},
        Run: func(_ context.Context, w *scenario.WorkloadContext) error {
            n := w.Int(0, 511)
            w.Always("round-trip", int(byte(n)) == n)
            return nil
        },
    })
}
GO
go mod download all
go test .
everett=.gosim/bin/everett
"$everett" fuzz --test TestByte --runs 10 --wall 60s --format text
```

Plain Go tries 0 and passes. Everett can generate values above 255, which lose
their high bit. Expect a violation and exit 1. In an existing module, skip
`go mod init`, merge the GoSim settings and put the test in your package.
Only the test needs the [scenario SDK](scenario-sdk.md).

## Fuzz a repository without writing a test

Run an installed `everett` from the module you want to explore:

```sh
everett discover ./...
everett fuzz ./... --runs 20 --wall 2m --format text
```

`discover` lists application targets and their literal standard Go ServeMux
routes, ordinary `TestXxx` targets, eligible free functions, and gaps for
unsupported signatures. It does not execute package initializers or target
code. `fuzz` copies the module to a disposable workspace, pins GoSim v0.9.2,
and generates a same-package test harness there. The checkout stays unchanged
and the workspace is removed after the campaign, including on cancellation.
Repository copies select a Go 1.26 toolchain accepted by GoSim
(`go1.26.9`); `GOTOOLCHAIN` may download it on first use.

Applications need a supported listener startup pattern:
`http.ListenAndServe`, `(*http.Server).ListenAndServe`, or
`net.Listen("tcp", address)` followed by `http.Serve`/`Server.Serve`. Literal
`Handle`/`HandleFunc` patterns on the default or an explicit `http.ServeMux`
seed traffic. Discovery follows imports transitively within the module, even
outside the package pattern. Only matching packages supply standalone targets. Loopback and port `0` bindings are mapped to simulated
listeners.
TLS, framework routers and dynamic route patterns are not discovered and are
reported as gaps. Ordinary tests run with seeded GoSim scheduling and keep
cleanup and skip behavior. Direct calls cover scalar, string, byte slice,
slice, struct and bounded acyclic pointer arguments; methods, generics,
variadics, interfaces, maps, channels, function values and imported types are
skipped with reasons.

Findings are labeled by origin: `application`, `test`, or `component`.
Component findings come from direct calls and do not claim HTTP reachability.
Two matching reruns are required for panics, runtime failures,
runtime-reported deadlocks and test failures; timeouts, harness faults,
unexplained worker loss and divergent reruns stay incomplete. The report keeps
attempted requests and observed handler entries separate, so a request
rejected before dispatch is counted as attempted but not reached.

Repository fuzzing is for trusted local repositories. It does not provision
credentials or external services; blocked startup is reported without falling
back to a successful mock. Request bodies and responses can contain sensitive
data and are retained with restricted permissions under `.gosim/findings`.
`replay --mode exact` rebuilds the generated target and rejects changed source,
harness or build identity before execution. `replay --mode regression` runs the
same concrete case on a changed build.

## Inspect and replay a program finding

Use the path printed by fuzz. In the fresh example directory you can run

```sh
casefile=$(find .gosim/findings -name finding-1.json -print -quit)
"$everett" inspect "$casefile"
"$everett" replay --mode exact "$casefile"
```

Inspection reads the saved JSON. Exact replay requires the original build,
inputs, simulation settings and evidence. Keep generated files in `.gosim/`
or outside the module so they don't change the build identity.

Try a wider conversion and check the same input against the changed build.

```sh
sed -i 's/int(byte(n))/int(uint16(n))/' byte_test.go
"$everett" replay --mode regression "$casefile"
```

Expect exit 0. Regression replay keeps the seed, inputs, fault profile and
declared checks. The failing check must still run.

## Run in CI

Use the command's exit status. Save the JSON report and `.gosim/findings/`.

| Exit | Meaning |
| --- | --- |
| 0 | All required checks passed for the cases tested. |
| 1 | Fuzz confirmed a violation, or replay found a violation. |
| 2 | Invalid setup, missing evidence, incompatible replay or incomplete checks. |

## Search options

| Flag | Default | Use |
| --- | --- | --- |
| `--test` |  | Select one top-level Go test registered with `scenario.RunWorkload`. |
| `--package` | `.` | Select the package containing the test. |
| `--seeds` | `1` | Simulation seeds or ranges separated by commas, such as `1-5,9`. |
| `--runs` | `5` (`100` in repository mode) | Cap worker runs. |
| `--wall` | `5s` (`5m` in repository mode) | Cap campaign wall time. |
| `--campaign-seed` | `1` | Seed host search choices and, by default, fresh input candidates. |
| `--input-seed` | `0` | Base independent input-decision seed for fresh candidates. |
| `--policy` | `guided` | Use `guided` or `uniform` parent selection. |
| `--format` | `json` | Use `text` for a short report or `trace` for detailed output. |
| `--output` | `.gosim/findings` | Choose where retained findings are stored. |

The worker module must declare GoSim's tool dependency and configuration.

A positional package pattern such as `./...` switches `fuzz` to repository
mode. `--test` and a package pattern are mutually exclusive; `--package`
belongs to the named-test mode. In repository mode `--runs` and `--wall` cover
exploration, including confirmation reruns. Discovery, module preparation and worker builds share a
separate five-minute limit. Each package builds once on first use. Remaining
targets that need a new worker are reported as unattempted when the limit
expires. Ready workers can continue until the exploration budget runs out.
Progress goes to stderr and the report separates preparation and exploration time.

By default, each repository target uses seeds 1, 2, 3 and so on. An explicit
`--seeds` list cycles independently for each target. Confirmations and replay
keep the original seed. Named tests retain their default seed of 1.
`everett discover ./...` previews the same targets without building or running
them.

A campaign is one fuzz command. It runs until a budget runs out or all targets finish. Without useful feedback it generates fresh inputs. After a
failure, new coverage, new fault or improved guidance, it also mutates earlier
inputs. Two confirmation runs per failing candidate are extra.

## Environment faults

Pass `--fault-profile profile.json` to fuzz. For example, enable `net` in
`gosim.json` and use a link between two simulated peers.

```json
{"version":1,"allow_overlap":false,"classes":[
  {"class":"network-partition","targets":["10.0.0.1->10.0.0.2"],
   "rate":0.2,"min_duration_ns":1000000,"max_duration_ns":5000000}
]}
```

Here each scheduled opportunity has a 20% chance of disconnecting the link
for 1–5 ms. The simulation seed and profile determine timing. Node and
filesystem targets must appear in `Workload.Nodes`.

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

- **Build fails** — Check the GoSim tool entry, compiler and `gosim.json`.
  Run `go mod download all` online before using `GOPROXY=off`.
- **Incomplete run** — Check the report for unevaluated properties, worker
  errors or a time limit. Increase `--wall` for a slow campaign.
- **Invalid artifact** — Use the finding JSON, up to 512 KiB. Its companion
  evidence file contains the confirmation runs.

To build from the Everett source directory, run
`GOTOOLCHAIN=go1.26.12 go build -o .gosim/everett ./cmd/everett`.
