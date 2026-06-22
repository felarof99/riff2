# riff scripts

Kind-specific, fiddly work lives here so the Go binary stays thin. Each script
is runnable by hand.

| Script | Args | Prints | Status |
|---|---|---|---|
| `spawn-claude.sh` | `SESSION [CWD] [CMD]` | `{kind,tmux_target,session_path}` | wired by `riff spawn` |
| `spawn-codex.sh` | `SESSION [CWD] [CMD]` | same shape | wired by `riff spawn` |
| `extract-claude.sh` | `SESSION_JSONL [N]` | last N assistant messages (`---` separated) | wired by `riff extract` |
| `extract-codex.sh` | `SESSION_JSONL [N]` | last N final-answer messages | wired by `riff extract` |

`RIFF_SCRIPTS_DIR` can point `riff extract` / `riff spawn` at an alternate script
directory, which is useful for tests and local experiments.

## Try the extract scripts now

They are read-only and need only `jq` and an existing session file:

```sh
scripts/extract-claude.sh ~/.claude/projects/<slug>/<uuid>.jsonl
scripts/extract-codex.sh  ~/.codex/sessions/2026/06/21/rollout-*.jsonl
```

## Tuning the spawn scripts

The two `sleep`s are guesses; override per machine:

```sh
RIFF_BOOT_WAIT=20 RIFF_STATUS_WAIT=5 scripts/spawn-claude.sh riff_debate1_1 "$PWD" claude
```

Claude discovery tries three paths in order: parse a `.jsonl` path from
`/status`, build one from a session UUID + the project-dir slug rule, else pick
the newest file that appeared since a pre-launch snapshot.

Codex discovery parses a full rollout path from `/status` or picks a new rollout
that appears during launch. Current Codex versions may expose only an opaque
session UUID before the first prompt; in that case the script fails honestly
instead of inventing a rollout filename. Bind manually after the first prompt
creates the rollout JSONL.
