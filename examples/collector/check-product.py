"""Build and test the collector offline outside Everett's Go module."""

import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile


PRODUCT = Path(__file__).resolve().parent / "product"
MODULE = "github.com/jalsol/everett/examples/collector/product"
OFFLINE = {
    **os.environ,
    "GOFLAGS": "",
    "GOTOOLCHAIN": "local",
    "GOPROXY": "off",
    "GOSUMDB": "off",
    "GOWORK": "off",
}


def main():
    with tempfile.TemporaryDirectory(prefix="collector-product-") as temporary:
        root = Path(temporary) / "product"
        shutil.copytree(PRODUCT, root)

        def go(*args):
            return subprocess.check_output(["go", *args], cwd=root, env=OFFLINE, text=True)

        go("mod", "init", MODULE)
        sources = {source.name for source in root.glob("*.go")}
        package = json.loads(go("list", "-json", "."))
        active = {
            name
            for field in ("GoFiles", "TestGoFiles", "XTestGoFiles")
            for name in package.get(field, [])
        }
        constraints = re.compile(r"^\s*//\s*(?:go:build|\+build)\b", re.MULTILINE)
        if sources != active or any(constraints.search((root / name).read_text()) for name in sources):
            raise SystemExit("Collector source must use the same files in every build.")

        nonstandard = set(go("list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".").split())
        if nonstandard != {MODULE}:
            raise SystemExit(f"Nonstandard product dependencies: {sorted(nonstandard - {MODULE})}")

        go("build", ".")
        print(go("test", "-count=1", ".").strip())


if __name__ == "__main__":
    main()
