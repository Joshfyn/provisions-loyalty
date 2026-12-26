#!/usr/bin/env bash
# Stops what dev-start.sh started.
set -uo pipefail

PIDS="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/.codespace/pids"
for f in "$PIDS"/*; do
  [[ -f "$f" ]] || continue
  pkill -P "$(cat "$f")" 2>/dev/null
  kill "$(cat "$f")" 2>/dev/null && echo "Stopped $(basename "$f")"
  rm -f "$f"
done
