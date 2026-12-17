# How a test becomes a replayable case

## Context

A workload is a Go test that requests inputs and checks named expectations.
A campaign repeats that workload within a time and run budget.

## Goals / Non-Goals

Make failures reproducible while leaving application logic in the test.
The search samples possible executions and cannot prove correctness.

## Decisions

1. **Run the test.** Plain Go supplies local defaults. During fuzzing, the CLI
   starts a fresh GoSim worker for each candidate. The simulation seed controls
   goroutine scheduling, virtual time and configured faults.
2. **Record inputs.** Save each requested value in order. Search can generate
   missing values. Replay rejects missing, extra or incompatible requests.
3. **Choose the next case.** Start with fresh inputs. New coverage, improved
   guidance, new faults and violations give earlier runs priority. After that,
   reserve every fourth candidate for fresh inputs and mutate earlier cases
   on other runs.
4. **Evaluate checks.** Declare checks before execution so skipped checks stay
   visible. Combine observations across runs using each check's rules.
5. **Confirm failures.** Repeat the case twice. Save the build identity,
   inputs, faults, observations and checksum. Exact replay checks the original
   execution. Regression replay checks the same case against changed code.

## Risks / Trade-offs

A worker timeout or lost response leaves evidence incomplete. Repeated
failures can describe one bug, so compare first failure and total failures
separately. Fault support depends on the enabled GoSim features.

## Migration Plan

Replace action registration with direct Go calls inside `scenario.RunWorkload`.
Move input choices to the point of use. Replace explore jobs with
[the fuzz and replay commands](../../../docs/user-manual.md).
