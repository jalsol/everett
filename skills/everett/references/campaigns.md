# Campaigns and replay

Adapt the package and test name. For a baseline omit the test filter when
all selected tests are relevant. Capture each report under a fresh name.

```sh
go test . -run '^TestCounter$' -count=1
mkdir -p .gosim
everett fuzz . --test TestCounter --runs 20 --wall 60s > .gosim/counter.json
```

Read JSON even on nonzero exit. Track runs used across campaigns and
deduct real elapsed time for any user deadline. Search runs exclude extra
confirmations. Preparation has a separate limit. Avoid starting a campaign
that cannot fit.

- Inspect repository.targets individually for project_test, status, reason,
  runs, histories, coverage and verdicts. Check whether the critical state
  was observed and which decisions varied. Exit 0 covers only exercised checks.
- Exit 1 indicates a confirmed failure and can coexist with blocked or
  incomplete tests. Read findings and match each target to its evidence.
- Exit 2 can indicate invalid arguments, no matches, a blocked build,
  timeout, failed confirmation or unmet required observation. Diagnose the
  reason. Missing evidence is neither a pass nor an application violation.

If the intended state is absent, change setup or bounds to reach it, then
compare coverage and evaluations. For example, reduce queue capacity until
producers actually encounter a full queue. Keep the correctness rule fixed.
Stop if another attempt would only repeat the same gap.

## Check a candidate

Use the artifact from the current finding, not a directory-wide first match.
The companion evidence contains confirmation attempts. Inspect the original
case and run its printed replay command before editing any build inputs.

```sh
everett inspect "$casefile"
everett replay --mode exact "$casefile"
```

Set casefile to the reported finding JSON path. For an original violation
expect exit 1 and matching evidence. Check valid usage, synchronization,
cleanup, the independent expected result and any simulator assumptions.
A reproducible misuse belongs to the workload. Withdraw that defect claim,
name any valid cases left untested, then correct and rerun the test if scope
and budget permit. Report incompatible
or inconsistent replay as inconclusive.

When a fix was requested, preserve test identity, decision order, bounds,
property IDs and kinds. After applying the fix run
`everett replay --mode regression "$casefile"`. Exit 0 must include the
formerly failing check. Report separately whether fresh exploration found
other failures. Never overwrite the original evidence.
