"""Run Everett's synthetic regression or bounded discovery checks."""

import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]
PRODUCT_SOURCE = Path("examples/collector/product/collector.go")
GO_ENV = {**os.environ, "GOTOOLCHAIN": "go1.26.12"}
OFFLINE_ENV = {**GO_ENV, "GOPROXY": "off"}
POLICIES = ("uniform", "guided")
SEEDS = (7, 19, 43)


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def prepare_corrected(root):
    shutil.copytree(
        ROOT, root, ignore=shutil.ignore_patterns(".git", ".gosim", "__pycache__"),
        symlinks=True,
    )
    path = root / PRODUCT_SOURCE
    source = path.read_text(encoding="utf-8")
    clear_queue = "\tc.queue = nil\n"
    require(source.count(clear_queue) == 1, "Expected one whole-queue clear in the baseline collector.")
    path.write_text(
        source.replace(clear_queue, "\tc.queue = slices.Delete(c.queue, 0, len(batch))\n"),
        encoding="utf-8",
    )
    subprocess.run(
        ["python3", "examples/collector/check-product.py"],
        cwd=root, env=OFFLINE_ENV, check=True,
    )


def build(root=ROOT):
    if root == ROOT:
        subprocess.run(["go", "mod", "download", "all"], cwd=root, env=GO_ENV, check=True)
    subprocess.run(
        ["go", "build", "-o", ".gosim/everett", "./cmd/everett"],
        cwd=root,
        env=OFFLINE_ENV,
        check=True,
    )


def build_worker(root):
    subprocess.run(
        ["go", "tool", "gosim", "build-tests", "./internal/replay"],
        cwd=root,
        env=OFFLINE_ENV,
        check=True,
    )


def run_everett(report, expected_exit, *args, root=ROOT):
    with report.open("w", encoding="utf-8") as output:
        result = subprocess.run(
            [root / ".gosim" / "everett", *args], cwd=root, env=OFFLINE_ENV, stdout=output,
        )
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


def validate_fixture(path):
    artifact = json.loads(path.read_text(encoding="utf-8"))
    scenario = artifact["scenario"]
    verdicts = artifact["expected"]["verdicts"]
    require(
        artifact["identity"]["test_id"] == "TestCollectorWorker"
        and artifact["identity"]["trace"] == "collector-peer-v1"
        and scenario["overlap"] == {"holds": True}
        and scenario["decisions"] == [
            {"action": "collect", "record": "B"},
            {"action": "finish-sync", "record": ""},
        ],
        f"{path} differs from the reviewed synthetic history.",
    )
    require(
        len(verdicts) == 1
        and verdicts[0]["name"] == "preserve-unacknowledged-record"
        and verdicts[0]["exercised"]
        and not verdicts[0]["passed"]
        and verdicts[0]["property"]["affected"] == ["B"],
        f"{path} has an unexpected preservation verdict.",
    )


def regression(reports):
    build_worker(ROOT)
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
    lost = corpus / "overlap-lost-record.json"
    validate_fixture(lost)
    saved = lost.read_bytes()
    reviewed = json.loads(saved)
    baseline = run_everett(reports / "lost-record.json", 1, "replay", "--mode", "regression", lost)
    witness = baseline["artifact"]
    require(
        baseline["peer_evidence"]["first_acknowledged"] == ["A"]
        and baseline["peer_evidence"]["expected_follow_up"] == ["B"]
        and baseline["peer_evidence"]["follow_up_uploads"] == []
        and baseline["verdicts"][0]["property"]["affected"] == ["B"]
        and witness["scenario"] == reviewed["scenario"],
        "The baseline must reproduce the reviewed omission with complete peer evidence.",
    )
    # Record an exact witness for this build even when the reviewed fixture
    # originated from a different build identity.
    witness_path = reports / "baseline-witness.json"
    witness_path.write_text(json.dumps(witness) + "\n", encoding="utf-8")
    run_everett(reports / "baseline-exact.json", 1, "replay", "--mode", "exact", witness_path)

    with tempfile.TemporaryDirectory(prefix="everett-correction-") as directory:
        corrected = Path(directory) / "checkout"
        prepare_corrected(corrected)
        build(corrected)
        build_worker(corrected)
        exact = run_everett(
            reports / "corrected-exact.json", 2, "replay", "--mode", "exact", witness_path, root=corrected,
        )
        require("incompatible replay" in exact["error"], "Exact mode must reject the changed build.")
        regression = run_everett(
            reports / "corrected-regression.json", 0,
            "replay", "--mode", "regression", witness_path, root=corrected,
        )
        artifact = regression["artifact"]
        verdicts = regression["verdicts"]
        require(
            artifact["identity"]["build_digest"] != witness["identity"]["build_digest"]
            and artifact["identity"]["trace"] == witness["identity"]["trace"]
            and artifact["scenario"] == reviewed["scenario"]
            and regression["peer_evidence"]["first_acknowledged"] == ["A"]
            and regression["peer_evidence"]["expected_follow_up"] == ["B"]
            and regression["peer_evidence"]["follow_up_uploads"] == ["B"]
            and len(verdicts) == 1 and verdicts[0]["exercised"] and verdicts[0]["passed"],
            "The corrected product must upload B and satisfy the check with the original decisions.",
        )

    require(lost.read_bytes() == saved, "The reviewed failure changed during regression.")
    require(json.loads(witness_path.read_bytes()) == witness, "The baseline witness changed during regression.")


def discovery(reports):
    for policy in POLICIES:
        for seed in SEEDS:
            report = reports / f"{policy}-{seed}.json"
            summary = run_everett(
                report, 1, "explore", "--policy", policy,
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
        # Let explore prepare the worker, as it does for a local user.
        discovery(reports)


if __name__ == "__main__":
    main()
