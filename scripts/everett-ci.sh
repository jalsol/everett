#!/bin/sh
set -eu

if [ "$#" -ne 2 ]; then
    printf 'Usage: %s regression|discovery REPORT_DIRECTORY\n' "$0" >&2
    exit 2
fi
job=$1
reports=$2
case "$job" in
    regression|discovery) ;;
    *) printf 'Unknown job %s\n' "$job" >&2; exit 2 ;;
esac
mkdir -p "$reports"

export GOTOOLCHAIN=go1.26.12
go mod download all
export GOPROXY=off
go tool gosim build-tests ./internal/replay
go build -o .gosim/everett ./cmd/everett

check() {
    expected=$1
    report=$2
    shift 2
    if .gosim/everett "$@" > "$report"; then
        actual=0
    else
        actual=$?
    fi
    if [ "$actual" -ne "$expected" ]; then
        cat "$report"
        printf '%s returned %s, expected %s\n' "$report" "$actual" "$expected" >&2
        exit 1
    fi
    printf '%s returned %s\n' "$report" "$actual"
}

if [ "$job" = regression ]; then
    go test -ldflags=-checklinkname=0 ./internal/replay -run '^TestWorkerCancellationAndCleanup$' -v
    corpus=docs/synthetic-regressions
    python3 - "$corpus" <<'PY'
import json
import sys
from pathlib import Path

root = Path(sys.argv[1])
for file, faulty in (("overlap-clean.json", False), ("overlap-faulty.json", True)):
    a = json.loads((root / file).read_text())
    assert a["identity"]["test_id"] == "TestCollectorWorker"
    assert a["scenario"]["overlap"] == {"faulty": faulty, "holds": True}
    assert a["scenario"]["decisions"] == [
        {"action": "collect-b", "record": "B"}, {"action": "finish-sync", "record": ""}
    ]
    verdict, = a["expected"]["verdicts"]
    assert verdict["name"] == "preserve-unacknowledged-record"
    assert verdict["exercised"] and verdict["passed"] != faulty
PY
    check 0 "$reports/clean.json" replay --mode regression "$corpus/overlap-clean.json"
    check 1 "$reports/faulty.json" replay --mode regression "$corpus/overlap-faulty.json"
else
    for policy in uniform guided; do
        for seed in 7 19 43; do
            check 1 "$reports/$policy-$seed.json" explore --faulty --policy "$policy" \
                --campaign-seed "$seed" --simulation-seed "$((seed + 101))" \
                --runs 8 --depth 2 --wall 5s --reduce-attempts 4 --output "$reports/findings"
        done
    done
    check 2 "$reports/wall-limit.json" explore --wall 10ms
    python3 - "$reports" <<'PY'
import json
import sys
from pathlib import Path

reports = Path(sys.argv[1])
limited = json.loads((reports / "wall-limit.json").read_text())
assert limited["campaign"]["stop"] == "wall-time-limit"
assert limited["campaign"]["remaining"] and not limited["campaign"]["exhaustive"]
for policy in ("uniform", "guided"):
    for seed in (7, 19, 43):
        summary = json.loads((reports / f"{policy}-{seed}.json").read_text())
        assert summary["version"] == 1 and summary["exit_code"] == 1
        assert summary["campaign"]["exhaustive"]
        finding, = summary["findings"]
        assert finding["confirmed"]
        assert finding["signature"]["affected"] == ["B"]
        assert Path(finding["artifact"]).is_file()
        assert Path(finding["evidence"]).is_file()
        assert finding["replay"] == ["everett", "replay", "--mode", "exact", finding["artifact"]]
PY
fi
