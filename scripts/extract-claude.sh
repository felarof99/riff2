#!/usr/bin/env bash
# extract-claude.sh — print the last (or last N) top-level assistant text
# message from a Claude session JSONL. Read-only.
#
# STATUS: wired into `riff extract` and still runnable standalone.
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
