#!/usr/bin/env bash
# F-9's done-when: settings exported from one install and imported on a
# fresh one (two containers, one after the other) come back the same.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
NOS_CONFIG_FILE="$(mktemp --suffix=.json)"
export NOS_CONFIG_FILE
trap 'rm -f "$NOS_CONFIG_FILE"' EXIT
ONLY=config-export "$ROOT/scripts/live-ui/run.sh"
ONLY=config-import "$ROOT/scripts/live-ui/run.sh"
