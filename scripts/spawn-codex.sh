#!/usr/bin/env bash
# spawn-codex.sh — launch a Codex agent in tmux and discover its rollout JSONL.
#
# STATUS: transcribed from the design doc, NOT yet wired into `riff spawn` and
# NOT yet verified end-to-end. Runnable by hand for testing the /status dance.
# Usage: spawn-codex.sh SESSION [CWD] [CMD]
# Prints one JSON line: {"kind":"codex","tmux_target":...,"session_path":...}
set -euo pipefail

session="$1"; cwd="${2:-$PWD}"; cmd="${3:-codex}"
boot_wait="${RIFF_BOOT_WAIT:-30}"; status_wait="${RIFF_STATUS_WAIT:-30}"

tmux new-session -d -s "$session" -c "$cwd"
tmux send-keys -t "$session" "$cmd" Enter
sleep "$boot_wait"

root="$HOME/.codex/sessions"
before="$(find "$root" -name 'rollout-*.jsonl' 2>/dev/null || true)"

tmux send-keys -t "$session" "/status" Enter
sleep "$status_wait"
pane="$(tmux capture-pane -t "$session" -p -S -)"
tmux send-keys -t "$session" Escape

# PRIMARY: a rollout path printed by /status
session_path="$(printf '%s\n' "$pane" | grep -oE '/[^[:space:]]+rollout-[^[:space:]]+\.jsonl' | tail -n1 || true)"

# FALLBACK: newest rollout that appeared/changed since the snapshot
if [ -z "$session_path" ] || [ ! -f "$session_path" ]; then
  session_path="$(find "$root" -name 'rollout-*.jsonl' -newermt "-${boot_wait}seconds -${status_wait}seconds" 2>/dev/null \
    | xargs -r ls -1t 2>/dev/null | grep -vxF "$before" | head -n1 || true)"
fi

if [ -z "$session_path" ] || [ ! -f "$session_path" ]; then
  echo "ERROR: could not discover Codex rollout jsonl for $session" >&2
  printf '%s\n' "$pane" >&2
  exit 3
fi

printf '{"kind":"codex","tmux_target":"%s","session_path":"%s"}\n' "$session" "$session_path"
