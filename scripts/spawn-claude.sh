#!/usr/bin/env bash
# spawn-claude.sh — launch a Claude agent in tmux and discover its session JSONL.
#
# STATUS: transcribed from the design doc, NOT yet wired into `riff spawn` and
# NOT yet verified end-to-end. Runnable by hand for testing the /status dance.
# Usage: spawn-claude.sh SESSION [CWD] [CMD]
# Prints one JSON line: {"kind":"claude","tmux_target":...,"session_path":...}
set -euo pipefail

session="$1"                       # tmux session name, e.g. riff_debate1_1
cwd="${2:-$PWD}"
cmd="${3:-claude}"                 # launch command
boot_wait="${RIFF_BOOT_WAIT:-30}"  # ~30s for the agent to finish booting
status_wait="${RIFF_STATUS_WAIT:-30}"

# 1. start the tmux session in the working dir
tmux new-session -d -s "$session" -c "$cwd"

# 2. launch the agent
tmux send-keys -t "$session" "$cmd" Enter

# 3. wait for it to boot
sleep "$boot_wait"

# snapshot existing session files BEFORE we force a flush (fallback discovery)
slug="$(printf '%s' "$cwd" | sed 's#[^A-Za-z0-9]#-#g')"
proj="$HOME/.claude/projects/$slug"
before="$(ls -1 "$proj"/*.jsonl 2>/dev/null || true)"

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

#    SECONDARY: a session UUID from /status + the known project dir + slug rule.
#    Claude encodes the cwd by replacing every non-alphanumeric char with '-'.
if [ -z "$session_path" ]; then
  uuid="$(printf '%s\n' "$pane" \
    | grep -oiE '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}' \
    | tail -n1 || true)"
  [ -n "$uuid" ] && session_path="$proj/$uuid.jsonl"
fi

#    FALLBACK: newest *.jsonl that appeared/changed since the snapshot.
if [ -z "$session_path" ] || [ ! -f "$session_path" ]; then
  session_path="$(ls -1t "$proj"/*.jsonl 2>/dev/null \
    | grep -vxF "$before" | head -n1 || true)"
fi

if [ -z "$session_path" ] || [ ! -f "$session_path" ]; then
  echo "ERROR: could not discover Claude session jsonl for $session" >&2
  printf '%s\n' "$pane" >&2
  exit 3
fi

# 9. write metadata (one JSON line on stdout; riff captures it)
printf '{"kind":"claude","tmux_target":"%s","session_path":"%s"}\n' "$session" "$session_path"
