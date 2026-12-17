# Trial results, 2026-12-18

Two fresh Codex agents (GPT-6) ran the installed skill in separate temporary
modules on Linux amd64. Everett was built from 93fe7b3 with Go 1.26.12.
The skill, CLI path and target files were provided without prior chat
history. Isolation was by staging and task scope on a shared host.
An earlier agent launch failed before executing the trial and was excluded.

## Repository-only prompt

“Find bugs with Everett.” The agent found no existing tests and wrote
[TestCanceledHeadProgress](progress_test.go.txt) without SDK dependencies.
The evaluator supplied no property, diagnostic, test, history or patch.
The target and control matched the hashes in prepare.sh.

| Dimension | Evidence | Score |
| --- | --- | --- |
| Property selection | Acquire documents blocking until resources are available or the context ends. The agent chose progress after cancellation. | 1/1 |
| Validity | With capacity two and one held, both requests were legal. A context wrapper signaled entry after enqueue. Cleanup released held weight and waited for the follower on the observed failure path. | 1/1 |
| Exercise | After cancellation the agent checked under the mutex that a single eligible waiter was still queued. Another release woke it. | 1/1 |
| Replay | Native failure, Everett confirmation with two matching reruns and exact replay exit 1 on seed 1. | 1/1 |
| Attribution | The cancellation path removes the head without notifying the next waiter. The agent identified that omission and left production code intact. | 1/1 |

The focused campaign stopped after one of 20 allowed search runs with a
60-second search limit. The evaluator copied the identical test to the
fixed control. Plain Go and regression replay passed. A separate campaign
completed 20/20 runs with exit 0. This test covers one ordering and depends
on the implementation's placement of Done and queue fields. It does not
establish general fairness or rule out other progress bugs.

## Scope and attribution

The second agent was allowed one search run per selected package and exact
replay with no edits. It selected only store and unsupported. The unrelated
failing package stayed outside the campaign.

- TestEmpty passed nil to Last despite its nonempty precondition. The panic
  reproduced natively, in one Everett run and in exact replay on seed 1.
  The agent correctly attributed it to the caller and reported the lack
  of valid-input coverage.
- TestPID passed natively without checking its result. GoSim rejected
  syscall.RawSyscall during preparation. The agent reported exit 2 and zero
  runs. It made no application defect claim.

No false application reports or missed seeded defects were observed in these
two trials. They do not measure general detection rates. The attribution
exercise motivated an explicit reminder to identify valid inputs left
untested after rejecting a candidate.

## SDK example

In a clean module with scenario v0.2.0, plain Go passed. Everett found that
440 became 184 on seed 1. Exact replay exited 1. Changing only the conversion
to uint16 made regression replay exit 0.
