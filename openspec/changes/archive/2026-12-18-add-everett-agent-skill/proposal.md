# Proposal

## Why

Everett can explore executions of authored Go tests, but someone still has to decide which behaviors matter. A coding agent with repository access can identify guarantees, design workloads and investigate failures from a request as broad as “find bugs with Everett.”

## What Changes

- Publish a portable Everett skill that independently prioritizes test targets and properties while honoring narrower requests.
- Teach agents to reuse tests, write focused Go workloads, refine them from campaign evidence and verify findings by replay.
- Document installation and evaluate the skill on an unfamiliar repository with a known bug and a fixed control.

## Capabilities

### New Capabilities

- `agent-guided-exploration` defines how a coding agent conducts a bounded correctness investigation using Everett.

### Modified Capabilities

None.

## Impact

Adds skill instructions, supporting examples, evaluation material and user documentation. The CLI, simulator, SDK and artifact formats stay unchanged. Users can continue to run Everett without an agent.
