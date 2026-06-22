#!/usr/bin/env bash
# spawn-claude.sh — launch a Claude agent in tmux and discover its session JSONL.
#
# Usage: spawn-claude.sh SESSION [CWD] [CMD]
# Prints one JSON line: {"kind":"claude","tmux_target":...,"session_path":...}
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "usage: spawn-claude.sh SESSION [CWD] [CMD]" >&2
  exit 2
fi

session="$1"                       # tmux session name, e.g. riff_debate1_1
cwd="${2:-$PWD}"
cmd="${3:-claude}"                 # launch command
boot_wait="${RIFF_BOOT_WAIT:-30}"  # ~30s for the agent to finish booting
status_wait="${RIFF_STATUS_WAIT:-30}"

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
    echo "warning: Claude session path does not exist yet: $path" >&2
  fi
  printf '{"kind":"claude","tmux_target":"%s","session_path":"%s"}\n' \
    "$(json_escape "$session")" "$(json_escape "$path")"
}

newest_new_session() {
  [ -d "$proj" ] || return 0
  for f in "$proj"/*.jsonl; do
    [ -e "$f" ] || continue
    if ! grep -Fxq "$f" "$before_file"; then
      printf '%s\t%s\n' "$(mtime "$f")" "$f"
    fi
  done | sort -rn | head -n1 | cut -f2-
}

# 1. start the tmux session in the working dir
tmux new-session -d -s "$session" -c "$cwd"

# 2. launch the agent
tmux send-keys -t "$session" "$cmd" Enter

# 3. wait for it to boot
sleep "$boot_wait"

# snapshot existing session files BEFORE we force a flush (fallback discovery)
slug="$(printf '%s' "$cwd" | sed 's#[^A-Za-z0-9]#-#g')"
proj="$HOME/.claude/projects/$slug"
before_file="$(mktemp)"
trap 'rm -f "$before_file"' EXIT
if [ -d "$proj" ]; then
  for f in "$proj"/*.jsonl; do
    [ -e "$f" ] || continue
    printf '%s\n' "$f" >> "$before_file"
  done
fi

# 4. ask for status
tmux send-keys -t "$session" "/status" Enter

# 5. wait for the status panel to render
sleep "$status_wait"

# 6. capture the full pane (scrollback included)
pane="$(tmux capture-pane -t "$session" -p -S -)"

# 7. press Escape to dismiss the status panel and return to the agent UI
tmux send-keys -t "$session" Escape

# 8. parse the session path.
#    PRIMARY: a full *.jsonl path printed by /status.
session_path="$(printf '%s\n' "$pane" | grep -oE '/[^[:space:]]+\.jsonl' | tail -n1 || true)"
if [ -n "$session_path" ]; then
  emit_metadata "$session_path"
  exit 0
fi

#    SECONDARY: a session UUID from /status + the known project dir + slug rule.
#    Claude encodes the cwd by replacing every non-alphanumeric char with '-'.
uuid="$(printf '%s\n' "$pane" \
  | grep -oiE '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}' \
  | tail -n1 || true)"
if [ -n "$uuid" ]; then
  emit_metadata "$proj/$uuid.jsonl"
  exit 0
fi

#    FALLBACK: newest *.jsonl that appeared since the snapshot.
session_path="$(newest_new_session || true)"
if [ -n "$session_path" ]; then
  emit_metadata "$session_path"
  exit 0
fi

echo "ERROR: could not discover a plausible Claude session jsonl for $session; use riff bind" >&2
printf '%s\n' "$pane" >&2
exit 3
