#!/usr/bin/env bash
# spawn-codex.sh — launch a Codex agent in tmux and discover its rollout JSONL.
#
# Usage: spawn-codex.sh SESSION [CWD] [CMD]
# Prints one JSON line: {"kind":"codex","tmux_target":...,"session_path":...}
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "usage: spawn-codex.sh SESSION [CWD] [CMD]" >&2
  exit 2
fi

session="$1"; cwd="${2:-$PWD}"; cmd="${3:-codex}"
boot_wait="${RIFF_BOOT_WAIT:-30}"; status_wait="${RIFF_STATUS_WAIT:-30}"

mtime() {
  stat -f '%m' "$1" 2>/dev/null || stat -c '%Y' "$1" 2>/dev/null || printf '0'
}

json_escape() {
  local s="$1"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//$'\n'/\\n}"
  s="${s//$'\r'/\\r}"
  s="${s//$'\t'/\\t}"
  printf '%s' "$s"
}

emit_metadata() {
  local path="$1"
  if [ ! -f "$path" ]; then
    echo "warning: Codex rollout path does not exist yet: $path" >&2
  fi
  printf '{"kind":"codex","tmux_target":"%s","session_path":"%s"}\n' \
    "$(json_escape "$session")" "$(json_escape "$path")"
}

newest_new_rollout() {
  [ -d "$root" ] || return 0
  while IFS= read -r f; do
    [ -f "$f" ] || continue
    if ! grep -Fxq "$f" "$before_file"; then
      printf '%s\t%s\n' "$(mtime "$f")" "$f"
    fi
  done < <(find "$root" -name 'rollout-*.jsonl' -type f 2>/dev/null) \
    | sort -rn | head -n1 | cut -f2-
}

tmux new-session -d -s "$session" -c "$cwd"
tmux send-keys -t "$session" "$cmd" Enter
sleep "$boot_wait"

root="$HOME/.codex/sessions"
before_file="$(mktemp)"
trap 'rm -f "$before_file"' EXIT
if [ -d "$root" ]; then
  find "$root" -name 'rollout-*.jsonl' -type f 2>/dev/null > "$before_file" || true
fi

tmux send-keys -t "$session" "/status" Enter
sleep "$status_wait"
pane="$(tmux capture-pane -t "$session" -p -S -)"
tmux send-keys -t "$session" Escape

# PRIMARY: a rollout path printed by /status
session_path="$(printf '%s\n' "$pane" | grep -oE '/[^[:space:]]+rollout-[^[:space:]]+\.jsonl' | tail -n1 || true)"
if [ -n "$session_path" ]; then
  emit_metadata "$session_path"
  exit 0
fi

# FALLBACK: newest rollout that appeared since the snapshot
session_path="$(newest_new_rollout || true)"
if [ -n "$session_path" ]; then
  emit_metadata "$session_path"
  exit 0
fi

echo "ERROR: could not discover a plausible Codex rollout jsonl for $session; use riff bind" >&2
echo "Codex /status may expose an opaque session id, but riff will not invent a rollout path from it." >&2
printf '%s\n' "$pane" >&2
exit 3
