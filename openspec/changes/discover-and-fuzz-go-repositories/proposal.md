# Proposal

## Why

Everett currently needs a named Go test that describes the workload. A developer evaluating an unfamiliar service should be able to find and replay failures before writing any Everett code.

## What Changes

- Run `everett fuzz ./...` or select one package. Preview targets with `everett discover ./...`.
- Start compatible Go applications and drive their HTTP endpoints with generated, concurrent and stateful requests.
- Reuse ordinary tests and generate bounded function inputs even when a service cannot start. Explain every gap and distinguish findings by origin.
- Generate everything in a disposable build workspace. Preserve explicit workload commands and existing replay files.
- Defer dependency provisioning, inferred business rules and framework-specific adapters beyond standard Go HTTP.

## Capabilities

### New Capabilities

- `repository-exploration` covers target selection, isolated execution, fallback, reporting and replay of generated campaigns.
- `http-application-exploration` covers application startup, route discovery and request generation through simulated HTTP.

### Modified Capabilities

## Impact

Changes affect cmd/everett, worker preparation and evidence in internal/replay, testprotocol, GoSim build configuration, fixtures and documentation. The existing scenario API remains available. The initial scope is a single Go module on Everett's supported toolchain.
