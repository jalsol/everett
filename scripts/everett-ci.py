"""Run Everett's synthetic regression or bounded discovery checks."""

import argparse
import json
import os
from pathlib import Path
import subprocess


ROOT = Path(__file__).resolve().parents[1]
EVERETT = ROOT / ".gosim" / "everett"
GO_ENV = {**os.environ, "GOTOOLCHAIN": "go1.26.12"}
OFFLINE_ENV = {**GO_ENV, "GOPROXY": "off"}
POLICIES = ("uniform", "guided")
SEEDS = (7, 19, 43)


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def build():
    subprocess.run(["go", "mod", "download", "all"], cwd=ROOT, env=GO_ENV, check=True)
    subprocess.run(
        ["go", "tool", "gosim", "build-tests", "./internal/replay"],
        cwd=ROOT,
        env=OFFLINE_ENV,
        check=True,
    )
    subprocess.run(
        ["go", "build", "-o", str(EVERETT), "./cmd/everett"],
        cwd=ROOT,
        env=OFFLINE_ENV,
        check=True,
    )


def run_everett(report, expected_exit, *args):
    with report.open("w", encoding="utf-8") as output:
        result = subprocess.run([EVERETT, *args], cwd=ROOT, env=OFFLINE_ENV, stdout=output)
    contents = report.read_text(encoding="utf-8")
    require(
        result.returncode == expected_exit,
        f"{report} returned {result.returncode}, expected {expected_exit}\n{contents}",
    )
    summary = json.loads(contents)
    require(
        summary["version"] == 1 and summary["exit_code"] == expected_exit,
        f"Unexpected summary version or exit code in {report}.",
    )
    print(f"{report} returned {result.returncode}", flush=True)
    return summary


def validate_fixture(path, faulty):
    artifact = json.loads(path.read_text(encoding="utf-8"))
    scenario = artifact["scenario"]
    verdicts = artifact["expected"]["verdicts"]
    require(
        artifact["identity"]["test_id"] == "TestCollectorWorker"
        and scenario["overlap"] == {"faulty": faulty, "holds": True}
        and scenario["decisions"] == [
            {"action": "collect-b", "record": "B"},
            {"action": "finish-sync", "record": ""},
        ],
        f"{path} differs from the reviewed synthetic history.",
    )
    require(
        len(verdicts) == 1
        and verdicts[0]["name"] == "preserve-unacknowledged-record"
        and verdicts[0]["exercised"]
        and verdicts[0]["passed"] == (not faulty),
        f"{path} has an unexpected preservation verdict.",
    )


def regression(reports):
    subprocess.run(
        [
            "go", "test", "-ldflags=-checklinkname=0", "./internal/replay",
            "-run", "^TestWorkerCancellationAndCleanup$", "-v",
        ],
        cwd=ROOT,
        env=OFFLINE_ENV,
        check=True,
    )
    corpus = ROOT / "docs" / "synthetic-regressions"
    clean = corpus / "overlap-clean.json"
    faulty = corpus / "overlap-faulty.json"
    validate_fixture(clean, faulty=False)
    validate_fixture(faulty, faulty=True)
    run_everett(reports / "clean.json", 0, "replay", "--mode", "regression", clean)
    run_everett(reports / "faulty.json", 1, "replay", "--mode", "regression", faulty)


def discovery(reports):
    for policy in POLICIES:
        for seed in SEEDS:
            report = reports / f"{policy}-{seed}.json"
            summary = run_everett(
                report, 1, "explore", "--faulty", "--policy", policy,
                "--campaign-seed", str(seed), "--simulation-seed", str(seed + 101),
                "--runs", "8", "--depth", "2", "--wall", "5s",
                "--reduce-attempts", "4", "--output", reports / "findings",
            )
            findings = summary["findings"]
            require(
                summary["campaign"]["exhaustive"] and len(findings) == 1,
                f"{report} must exhaust the frontier and report one finding.",
            )
            finding = findings[0]
            require(
                finding["confirmed"]
                and finding["signature"]["affected"] == ["B"]
                and Path(finding["artifact"]).is_file()
                and Path(finding["evidence"]).is_file()
                and finding["replay"] == ["everett", "replay", "--mode", "exact", finding["artifact"]],
                f"{report} must retain a confirmed violation for B with exact replay evidence.",
            )

    report = reports / "wall-limit.json"
    campaign = run_everett(report, 2, "explore", "--wall", "10ms")["campaign"]
    require(
        campaign["stop"] == "wall-time-limit" and campaign["remaining"] and not campaign["exhaustive"],
        f"{report} must retain unexplored choices after the wall-time cutoff.",
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("regression", "discovery"))
    parser.add_argument("report_directory", type=Path)
    args = parser.parse_args()
    reports = args.report_directory.resolve()
    reports.mkdir(parents=True, exist_ok=True)

    build()
    if args.mode == "regression":
        regression(reports)
    else:
        discovery(reports)


if __name__ == "__main__":
    main()
