#!/bin/sh
set -eu

exec "$(dirname "$0")/../examples/collector/run.sh" "$@"
