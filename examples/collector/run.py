"""Run and verify the collector demo using the SDK or Everett's GoSim CLI."""

import argparse
import json
import os
from pathlib import Path
import subprocess


ROOT = Path(__file__).resolve().parents[2]
REPORTS = ROOT / ".gosim" / "demo"
GO_ENV = {**os.environ, "GOTOOLCHAIN": "go1.26.12"}
OFFLINE_ENV = {**GO_ENV, "GOPROXY": "off"}

EXPECTED_SDK_OUTPUT = """\
Fixture | Decisions | Final queue | Preservation
clean | finish-sync, collect-b | [B] | satisfied
clean | collect-b, finish-sync | [B] | satisfied
faulty | finish-sync, collect-b | [B] | satisfied
faulty | collect-b, finish-sync | [] | violation
"""


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def run_sdk():
    result = subprocess.run(
        ["go", "run", "./examples/collector/cmd/demo"],
        cwd=ROOT,
        env=GO_ENV,
        text=True,
        stdout=subprocess.PIPE,
        check=True,
    )
    print(result.stdout, end="")
    require(result.stdout == EXPECTED_SDK_OUTPUT, "Unexpected SDK outcomes for the four collector cases.")


def run_everett(name, expected_exit, *args):
    report_path = REPORTS / f"{name}.json"
    command = [str(ROOT / ".gosim" / "everett"), *args]
    with report_path.open("w", encoding="utf-8") as report:
        result = subprocess.run(command, cwd=ROOT, env=OFFLINE_ENV, stdout=report)
    contents = report_path.read_text(encoding="utf-8")
    require(
        result.returncode == expected_exit,
        f"{name} exited {result.returncode}, expected {expected_exit}\n{contents}",
    )
    data = json.loads(contents)
    require(data["version"] == 1 and data["exit_code"] == expected_exit, f"Unexpected report for {name}.")
    print(f"{name} returned {result.returncode}", flush=True)
    return data


def run_gosim():
    subprocess.run(["go", "mod", "download", "all"], cwd=ROOT, env=GO_ENV, check=True)
    for args in (
        ["tool", "gosim", "build-tests", "./internal/replay"],
        ["build", "-o", ".gosim/everett", "./cmd/everett"],
        ["test", "-ldflags=-checklinkname=0", "./internal/replay", "-run", "^TestOverlapOrderings$"],
    ):
        subprocess.run(["go", *args], cwd=ROOT, env=OFFLINE_ENV, check=True)
    print("GoSim checked the final queue in all four cases. Only the faulty overlap loses it.", flush=True)

    REPORTS.mkdir(parents=True, exist_ok=True)
    clean = run_everett("clean", 0, "explore")
    faulty = run_everett("faulty", 1, "explore", "--faulty", "--output", str(REPORTS / "findings"))
    incomplete = run_everett("incomplete", 2, "explore", "--runs", "1")

    require(
        clean["campaign"]["exhaustive"]
        and clean["campaign"]["coverage"]["queue"]["transitions"] > 0
        and len(clean["verdicts"]) == 2
        and all(v["exercised"] and v["passed"] for v in clean["verdicts"]),
        "Both clean completion orders must satisfy preservation.",
    )
    require(
        incomplete["campaign"]["remaining"] and not incomplete["campaign"]["exhaustive"],
        "The incomplete campaign must retain unexplored choices.",
    )
    findings = faulty["findings"]
    require(
        len(findings) == 1 and findings[0]["confirmed"]
        and findings[0]["signature"]["affected"] == ["B"],
        "Expected one confirmed finding for record B.",
    )
    artifact_path = findings[0]["artifact"]
    inspected = run_everett("inspected", 0, "inspect", artifact_path)["artifact"]
    require(
        [decision["action"] for decision in inspected["scenario"]["decisions"]]
        == ["collect-b", "finish-sync"],
        "The finding must commit B before finishing sync.",
    )
    exact = run_everett("exact", 1, "replay", "--mode", "exact", artifact_path)
    final = exact["artifact"]["expected"]["records"][-1]["observation"]
    require(
        final["kind"] == "final" and not final["records"],
        "The replayed faulty overlap must leave the queue empty.",
    )
    print(f"Reports are in {REPORTS}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("sdk", "gosim"))
    mode = parser.parse_args().mode
    if mode == "sdk":
        run_sdk()
    else:
        run_gosim()


if __name__ == "__main__":
    main()
