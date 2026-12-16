# Proposal

## Why

The collector currently owns an Everett runner and reports its own correctness evidence. Milestone 4 will show that a developer can reproduce a concurrency defect while keeping an ordinary Go product independent of the test framework.

## What Changes

- Run the same collector package in native Go tests and a GoSim worker. Keep the faulty queue clear as the discovery target.
- Move coordination into an external harness that calls the public API and controls when a peer acknowledges an upload.
- Detect missing records through a subsequent full sync. Distinguish missing evidence from an observed omission.
- Discover both completion orders, replay the failure exactly and verify a product-only fix with the same harness and saved decisions.

## Capabilities

### New Capabilities

- `product-integration` covers product independence, external control and observable evidence for the collector campaign.

### Modified Capabilities

None. The harness uses the existing operation, evaluation, exploration and replay contracts.

## Impact

The work affects `examples/collector`, the overlap worker, coverage projections, CLI reports, regression fixtures, CI and documentation. The collector trace changes because the harness cannot read private queue state. Earlier evidence must remain identifiable. General worker registration and support for arbitrary binaries are outside this milestone.
