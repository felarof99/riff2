# riff scripts

Kind-specific, fiddly work lives here so the Go binary stays thin. Each script
is runnable by hand.

| Script | Args | Prints | Status |
|---|---|---|---|
| `spawn-claude.sh` | `SESSION [CWD] [CMD]` | `{kind,tmux_target,session_path}` | **transcribed, not wired, unverified** |
| `spawn-codex.sh` | `SESSION [CWD] [CMD]` | same shape | **transcribed, not wired, unverified** |
| `extract-claude.sh` | `SESSION_JSONL [N]` | last N assistant messages (`---` separated) | **transcribed, not wired; smoke-tested on synthetic data** |
| `extract-codex.sh` | `SESSION_JSONL [N]` | last N final-answer messages | **transcribed, not wired; smoke-tested on synthetic data** |

"Not wired" means the Go commands (`riff spawn`, `riff extract`) do **not** call
these yet — they return clear not-implemented errors. Wiring them is the next
step (see the build order in the top-level `README.md`).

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

Discovery tries three paths in order: parse a `.jsonl` path from `/status`, build
one from a session UUID + the project-dir slug rule, else pick the newest file
that appeared since a pre-launch snapshot. The fallback means spawn can still
succeed even if `/status` prints nothing parseable.
