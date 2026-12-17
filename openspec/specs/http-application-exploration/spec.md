# http-application-exploration Specification

## Purpose

Exercise running Go HTTP applications through their public endpoints in a repeatable simulated environment.

## Requirements

### Requirement: Real application startup
Everett SHALL run compatible main packages inside simulation and direct generated traffic only to their simulated listeners.

#### Scenario: Standard server
- **WHEN** a test-free application registers literal method and path patterns on the default or an explicit standard Go ServeMux and starts listening
- **THEN** Everett waits for readiness, sends requests through the listener and stops the server at case completion

#### Scenario: Startup blocked
- **WHEN** the service requires an unavailable external dependency
- **THEN** Everett reports the observed startup failure without contacting host services or substituting a successful mock

### Requirement: Request variation
Everett SHALL exercise discovered routes with method-correct requests, path values, simple query parameters and JSON bodies including boundary, empty and malformed cases.

#### Scenario: Invalid JSON
- **WHEN** malformed JSON triggers an observable handler panic recovered by the HTTP server
- **THEN** Everett records the request and attributes the panic to the application for confirmation

#### Scenario: Ambiguous response
- **WHEN** a handler returns HTTP 500 without a recorded failure
- **THEN** the response is a candidate observation only

### Requirement: Stateful concurrent clients
Everett SHALL support bounded request sequences with scalar ID reuse within a case and overlapping requests from simulated clients.

#### Scenario: Shared order
- **WHEN** POST /orders returns a JSON id and GET and DELETE /orders/{id} are available
- **THEN** Everett can exercise overlapping GET and DELETE requests using that ID and retain the sequence and concurrency grouping for replay

### Requirement: Route evidence
Everett SHALL distinguish discovered routes, attempted requests and observed handler entries.

#### Scenario: Request rejected before dispatch
- **WHEN** middleware rejects a request before the registered handler runs
- **THEN** Everett counts the attempt, reports the response and excludes that handler from the reached count
