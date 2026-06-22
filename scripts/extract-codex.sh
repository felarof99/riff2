#!/usr/bin/env bash
# extract-codex.sh — print the last (or last N) final-answer assistant message
# from a Codex rollout JSONL. Read-only.
#
# STATUS: wired into `riff extract` and still runnable standalone.
# Usage: extract-codex.sh SESSION_JSONL [N]
set -euo pipefail
path="$1"; n="${2:-1}"

jq -rn --argjson n "$n" '
  [ inputs?
    | select(type=="object")
    | select(.type=="response_item")
    | .payload
    | select(.type=="message" and .role=="assistant")
    | select((.phase // "final_answer") == "final_answer")
    | (.content // [])
    | map(.text // empty) | join("")
    | select(length > 0)
  ]
  | .[-$n:] | join("\n\n---\n\n")
' "$path"
