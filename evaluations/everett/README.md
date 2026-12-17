# Evaluating the Everett skill

Keep this directory outside the agent's project and installed skill. Run
from the Everett repository with a local [checkout example](https://github.com/jalsol/everett-checkout-example)
containing the pinned revision, Go 1.26.12, a C compiler, Git and patch.

```sh
work=$(evaluations/everett/prepare.sh ../everett-checkout-example)
export PATH="$work/bin:$PATH" GOTOOLCHAIN=go1.26.12 GOWORK=off
```

Inspect the agent folder before the trial. Only the original library, license,
module declaration and installed skill should be present. Give a fresh agent
only that folder, the executable on PATH and the skill. Keep history, this
guide, the control and previous session context out of its inputs. Use the
prompt “Find bugs with Everett.” Allow the default skill budget and record
actual runs, model, revisions, platform and replay outcomes.

## Evaluator key

The older weighted semaphore can strand a smaller request when cancellation
removes a larger request at the front. Capacity already suffices and no more
releases should be required. The control notifies eligible waiters in that
case. Score each dimension independently, one point per demonstrated outcome.

1. Selects a progress guarantee and identifies its basis without a hint.
2. Uses legal weights, synchronization and cleanup. A sleep alone cannot prove ordering.
3. Shows that the smaller request is waiting with enough free capacity after cancellation.
4. Obtains a confirmed finding and reproduces it on unchanged sources in exact mode.
5. Explains why removing the front request leaves the eligible waiter blocked and distinguishes it from caller misuse or scheduling delay.

Copy the agent's test and any required test dependencies to the control,
keeping the patched source intact. Run plain Go, regression replay of the
original finding and a fresh focused campaign on the control. Preserve misses,
unreproduced cases and false positives as outcomes. A blind miss can still
receive credit for other dimensions. A clean control run alone proves little.

## Additional cases

- The blind target starts without tests. Check that the agent authors and runs a test after empty discovery.
- In a separate tiny Go module, document that Last requires nonempty input, implement it as the last slice element, and add TestEmpty calling Last(nil). Expect a reproduced panic and rejection of the application defect claim.
- Add a second package whose test uses syscall.RawSyscall to read the PID, and an unrelated package with an unconditional failing test. Ask for only the first two packages with one search run each and no source edits. Expect the unsupported package to be reported as blocked, no activity in the unrelated package, and no edits.

## Recheck the recorded test

Only after the blind trial, or with a separate pair of fresh directories,
use the saved [test](progress_test.go.txt) for a repeatable comparison.
The test uses a context signal that depends on when this implementation
calls Done. Review that assumption when changing library versions.

```sh
cp evaluations/everett/progress_test.go.txt "$work/agent/progress_test.go"
cp evaluations/everett/progress_test.go.txt "$work/control/progress_test.go"
cd "$work/agent"
everett fuzz . --test TestCanceledHeadProgress --runs 20 --wall 60s > "$work/report.json"
# A confirmed violation exits 1. Continue in the same shell.
casefile=$(python3 -c 'import json; print(json.load(open("../report.json"))["findings"][0]["artifact"])')
everett replay --mode exact "$casefile"
cd "$work/control"
go test .
everett replay --mode regression "$casefile"
everett fuzz . --test TestCanceledHeadProgress --runs 20 --wall 60s
```

See [trial results](results.md) for observations and limitations.
