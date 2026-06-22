#!/usr/bin/env bash
# extract-claude.sh — print the last (or last N) top-level assistant text
# message from a Claude session JSONL. Read-only.
#
# STATUS: transcribed from the design doc, NOT yet wired into `riff extract`.
# This one is testable standalone TODAY: point it at a real session file.
# Usage: extract-claude.sh SESSION_JSONL [N]
set -euo pipefail
path="$1"; n="${2:-1}"

# One JSON record per line. `fromjson?`/`inputs?` skips a half-written trailing line.
jq -rn --argjson n "$n" '
  [ inputs?
    | select(type=="object")
    | select(.type=="assistant" and (.isSidechain != true))
    | (.message.content // [])
    | map(select(.type=="text") | .text) | join("")
    | select(length > 0)
  ]
  | .[-$n:] | join("\n\n---\n\n")
' "$path"
