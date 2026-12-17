---
name: everett
description: Use Everett to find correctness bugs in Go repositories, choose properties independently, write or improve concurrent Go tests and scenario workloads, and investigate or replay findings. Use for broad Everett investigations and focused requests about a package, guarantee, or saved case.
---

# Investigate Go programs with Everett

For “find bugs with Everett”, choose what to test yourself. For a narrower
request, keep the user's package, property, budget and edit boundaries.
For a saved case, start with replay. Only change production behavior when
asked to fix it.

## Choose a claim

Read public contracts, tests, callers and the implementation. Look for a
state transition where the implementation could break an observable promise.
Rank candidates by impact, a concrete risky interaction, gaps in existing
tests and whether you can independently tell success from failure.

Before exercising the target, state the selected guarantee, its source,
why it matters and a sequence that could falsify it. Mark assumptions as
hypotheses. An undocumented ordering or a preferred error value alone
cannot establish a defect.

## Exercise the claim

In the trusted module run `everett discover ./...` or narrow the pattern.
Read [workloads](references/workloads.md) for test selection, input design
and simulator limits. Run relevant existing tests as a baseline. If none
match, write the smallest useful test within scope. Reuse an ordinary test
when scheduling alone is interesting. Use the [SDK example](references/example.md)
when varying inputs or recording properties helps.

Track one investigation budget across attempts. Honor user limits first.
Otherwise allow one baseline and up to two focused campaigns, each at most
20 search runs and 60 seconds of search. Skip an empty baseline. Reserve
time for worker builds, confirmations and replay. CLI search limits alone
cannot enforce a total elapsed deadline. Stop early on a verified finding,
when no useful refinement remains or when the budget runs out.

## Learn from each run

Use [campaigns and replay](references/campaigns.md) to interpret each target.
If the critical state never occurred, change one precondition or operation
and check for evidence that the next run reached it. Preserve the original
build and replay findings before revising tests.

Report the chosen property and basis, edits, commands, budget spent, observed
coverage and gaps. For a defect include package and test, expected and
actual behavior, triggering interaction, artifact path, seed, exact command
and replay result. Separate observed facts from suspected causes. Preserve
the reproducer. A clean bounded search establishes only what it exercised.
