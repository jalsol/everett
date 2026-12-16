# Scenario SDK

The runner records application milestones and coordinates operations using
ordinary Go concurrency. GoSim supplies the virtual clock when the same code
runs inside a simulation worker.

| Command | Behavior |
| --- | --- |
| Start | Register a handle in the current epoch and launch an available action. |
| Await | Wait for the requested milestone occurrence, including occurrences already in the journal. |
| Release | Resume one enabled checkpoint using its exact occurrence. |
| Join | Read the terminal result or wait for completion. |
| Cancel | Request cancellation through the action's context. |
| Observe | Copy the evidence recorded through the current boundary. |
| AdvanceTime | Wait on the scenario clock while other work progresses. |
| Restart | Use the device adapter to restart gracefully or after a crash and open a new epoch. |

The example exercises all eight commands. [Runnable example](../scenario/example_test.go)

```sh
GOTOOLCHAIN=go1.26.12 go test ./scenario -run '^ExampleRunner$'
```
