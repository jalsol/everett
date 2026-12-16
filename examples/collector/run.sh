#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."

export GOTOOLCHAIN=go1.26.12
go mod download all
export GOPROXY=off
go tool gosim build-tests ./internal/replay
go build -o .gosim/everett ./cmd/everett

mkdir -p .gosim/demo
check() {
    expected=$1
    name=$2
    shift 2
    if .gosim/everett "$@" > ".gosim/demo/$name.json"; then
        actual=0
    else
        actual=$?
    fi
    if [ "$actual" -ne "$expected" ]; then
        cat ".gosim/demo/$name.json"
        printf '%s returned %s, expected %s\n' "$name" "$actual" "$expected" >&2
        exit 1
    fi
    printf '%s returned %s\n' "$name" "$actual"
}

check 0 clean explore
check 1 faulty explore --faulty --output .gosim/demo/findings
check 2 incomplete explore --runs 1

finding=$(python3 - <<'PY'
import json
from pathlib import Path

directory = Path(".gosim/demo")

def read(name):
    data = json.loads((directory / (name + ".json")).read_text())
    assert data["version"] == 1
    return data

clean, faulty, incomplete = map(read, ("clean", "faulty", "incomplete"))
assert clean["campaign"]["exhaustive"]
assert clean["campaign"]["coverage"]["queue"]["transitions"] > 0
assert all(v["exercised"] and v["passed"] for v in clean["verdicts"])
assert faulty["findings"][0]["confirmed"]
assert incomplete["campaign"]["remaining"] and not incomplete["campaign"]["exhaustive"]
print(faulty["findings"][0]["artifact"])
PY
)
check 0 inspected inspect "$finding"
check 1 exact replay --mode exact "$finding"
printf 'Reports are in .gosim/demo\n'
