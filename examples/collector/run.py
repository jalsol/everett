"""Run and verify the collector demo using Everett's GoSim CLI."""

import json
import os
from pathlib import Path
import subprocess


ROOT = Path(__file__).resolve().parents[2]
REPORTS = ROOT / ".gosim" / "demo"
GO_ENV = {**os.environ, "GOTOOLCHAIN": "go1.26.12"}
OFFLINE_ENV = {**GO_ENV, "GOPROXY": "off"}


def require(condition, message):
    if not condition:
        raise SystemExit(message)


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


def main():
    subprocess.run(["go", "mod", "download", "all"], cwd=ROOT, env=GO_ENV, check=True)
    # The collector runs inside the GoSim worker test in internal/replay.
    for args in (
        ["tool", "gosim", "build-tests", "./internal/replay"],
        ["build", "-o", ".gosim/everett", "./cmd/everett"],
    ):
        subprocess.run(["go", *args], cwd=ROOT, env=OFFLINE_ENV, check=True)

    REPORTS.mkdir(parents=True, exist_ok=True)
    explored = run_everett("explore", 1, "explore", "--output", str(REPORTS / "findings"))
    campaign = explored["campaign"]
    histories = campaign["histories"]
    first_choices = [history for history in histories if history.get("parent") == "root"]
    require(
        campaign["exhaustive"] and len(first_choices) == 2
        and all(history.get("verified_prefix") for history in first_choices)
        and len({history["verified_prefix"] for history in first_choices}) == 1
        and not any(history.get("rejection") for history in histories),
        "Discovery must exhaust both branches from the same verified prefix.",
    )

    def actions(history):
        return tuple(decision["action"] for decision in history["decisions"])

    overlap = ("collect", "finish-sync")
    serial = ("finish-sync", "collect")
    completed = {actions(history): history for history in histories if not history.get("frontier")}
    require(set(completed) == {overlap, serial}, "Discovery must retain both completion orders.")
    for order, status, uploads in ((overlap, "violation", []), (serial, "satisfied", ["B"])):
        history = completed[order]
        verdicts = history["verdicts"]
        require(
            history.get("verified_prefix")
            and len(verdicts) == 1 and verdicts[0]["exercised"]
            and verdicts[0]["property"]["Status"] == status
            and history["peer_evidence"]["follow_up_uploads"] == uploads,
            f"Unexpected preservation evidence for {order}.",
        )

    findings = explored["findings"]
    require(
        len(findings) == 1 and findings[0]["confirmed"]
        and findings[0]["signature"]["affected"] == ["B"],
        "Expected one confirmed finding for record B.",
    )
    artifact_path = findings[0]["artifact"]
    inspection = run_everett("inspected", 0, "inspect", artifact_path)
    saved = inspection["artifact"]
    require(
        actions(saved["scenario"]) == overlap
        and inspection["peer_evidence"] == {
            "accepted": ["A", "B"], "first_uploads": ["A"], "first_acknowledged": ["A"],
            "expected_follow_up": ["B"], "follow_up_uploads": [],
        },
        "Inspection must show acceptance of B, acknowledgment of A, and an empty follow-up.",
    )
    exact = run_everett("exact", 1, "replay", "--mode", "exact", artifact_path)
    require(
        saved["expected"]["checksum"] and exact["artifact"]["expected"] == saved["expected"],
        "Exact replay must reproduce the saved trace, verdict, and checksum.",
    )
    print(f"Failing scenario: {' -> '.join(overlap)}")
    print("Expected follow-up: [B]")
    print("Observed follow-up uploads: []")
    print(f"Reports are in {REPORTS}")


if __name__ == "__main__":
    main()
