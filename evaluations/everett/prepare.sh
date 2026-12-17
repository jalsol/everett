#!/usr/bin/env bash
# Prepare local evaluation inputs from a checkout. No network or global install.
set -euo pipefail
repo=${1:?Pass the path to everett-checkout-example}
root=$(cd "$(dirname "$0")/../.." && pwd)
rev=85f07b8f60c9a8fe87c4f97df8ef538cec61039f
work=$(mktemp -d)
export GOTOOLCHAIN=go1.26.12 GOWORK=off
mkdir -p "$work"/{agent/.agents/skills,control,bin}
(cd "$root" && go build -o "$work/bin/everett" ./cmd/everett)
for file in LICENSE semaphore.go; do
    git -C "$repo" show "$rev:upstream/$file" > "$work/agent/$file"
done
(cd "$work/agent" && go mod init example.org/resource)
cp "$work/agent"/{go.mod,LICENSE,semaphore.go} "$work/control/"
git -C "$repo" show "$rev:upstream-fix.patch" | patch -s -d "$work/control" -p2
cp -R "$root/skills/everett" "$work/agent/.agents/skills/"
(cd "$work" && sha256sum -c - >&2 <<'HASHES'
0e1719c27a7e3b0e0e465b3dd451af2dafdc298132734cf6093ab1b1a017c888  agent/semaphore.go
76eabfcaddba0a94e111913a658f39ca461a3d52e64a7c15477ed703b8091aef  control/semaphore.go
HASHES
)
printf '%s\n' "$work"
