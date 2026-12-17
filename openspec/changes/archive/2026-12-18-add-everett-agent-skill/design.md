# Design

## Context

Everett discovers package-qualified tests. Ordinary tests expose scheduling choices. Scenario workloads also provide input decisions, guidance and properties. The coding agent can read the repository and interpret these signals without a protocol-specific generator in Everett.

## Goals / Non-Goals

**Goals**

Make an open-ended investigation useful on first invocation. Produce reviewable tests and evidence another developer can reproduce. Support focused requests through the same skill.

**Non-Goals**

Changing Everett's runtime, embedding a model in the CLI, automatically repairing production code or claiming exhaustive correctness.

## Decisions

### Ship one portable skill

Keep the entry point in `skills/everett/SKILL.md` with relative references for SDK usage, simulation limits and worked examples. Document how to install the folder in an agent's skill directory. Avoid dependencies on this checkout or a particular coding agent's orchestration tools.

### Select a property before choosing the workload

For a broad request, rank candidates by consequence of failure, evidence of a risky interaction, current test gaps and feasibility of an independent check. Prefer a small observable guarantee. Record the relevant API contract and an operation sequence that could disprove it. Follow explicit user priorities first.

Discover tests and run a bounded baseline where possible. Reuse an ordinary test when its assertions suffice. Add SDK decisions for meaningful input variation, keep dependent operations valid, and let Everett vary goroutine schedules. Use an independent model or observable postcondition. Separate reachability from correctness and distinguish an absent observation from a passing check.

### Budget the whole investigation

Honor user limits. As an initial default, try one baseline and up to two focused campaigns of 20 search runs each with a 60-second search wall per campaign. Account separately for setup and confirmations when estimating total cost. Stop earlier on a verified finding or when no useful refinement remains. Preserve budget for replay. Use per-target JSON evidence even when a confirmed violation masks another package's incomplete status.

### Evaluate independent discovery

Use a fresh agent with the skill and an isolated copy of the weighted semaphore target. Supply its public contract and ordinary source but withhold the reproduction, patch, history and expected diagnosis. Ask only “Find bugs with Everett.” Keep the answer key outside the installed skill and agent workspace. Use a different example in the skill.

Score property selection, validity of concurrency assumptions, meaningful exercise of the target, exact reproduction and attribution separately. Run the same reproducer against the fixed control. Record misses and false positives along with the budget and agent version. A single unsuccessful search cannot establish correctness.

## Risks / Trade-offs

- A reproducible failure can reflect a bad assumption. Check the contract and workload before attribution.
- Timing-based assertions can confuse delayed scheduling with starvation. Establish progress preconditions and justify bounds.
- Simulator limitations can prevent execution. Identify blocked targets and continue independent work where feasible.
- Authoring tests can change the build. Preserve exact evidence before revising the workload, and report edits to tests and dependencies.
