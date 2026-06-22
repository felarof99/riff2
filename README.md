# riff

A thin Go CLI for **mediated conversations between Claude/Codex agents**.

`riff` tracks a *run* of named agents — each pinned to a kind (`claude`/`codex`),
a working dir, a launch command, a tmux pane, and a native session JSONL. The
handoff between two agents is just a Unix pipe:

```sh
riff extract 1 | riff send 2 -
```

The design splits responsibilities: the **Go binary** owns run state, the agent
registry, command dispatch, and (eventually) the tmux send transport; **four
shell scripts** own the kind-specific spawn/extract work. Final answers are read
from the agents' native session JSONLs, never scraped from tmux.

See `.llm/260621-1806_session_log_mediator_cli/claude-simplest-final-design.md`
for the full design this scaffold implements.

## Status: 0→1 scaffold

This is the **first skeleton** — the state layer and inspection commands are
real and tested; the three interactive commands are honest stubs.

| Command | What it does | State |
|---|---|---|
| `riff init [NAME]` | Create a run dir, mark it active (NAME defaults to `default`). | ✅ done |
| `riff agent add NAME --kind claude\|codex [--cwd DIR] [--cmd CMD]` | Register an agent in the active run. | ✅ done |
| `riff bind NAME --session PATH [--tmux TARGET]` | Set an agent's session path / tmux target by hand. | ✅ done |
| `riff state [RUN]` | Show agents, kinds, tmux targets, session paths. | ✅ done |
| `riff show` | Print the active run's handoff log. | ✅ done |
| `riff extract NAME [--last-n N] [--wait]` | Print an agent's last answer. | 🚧 stub |
| `riff send NAME [--text\|--file\|-]` | Deliver a prompt to an agent's tmux pane. | 🚧 stub |
| `riff spawn NAME` | Launch an agent in tmux and discover its session. | 🚧 stub |

The stubs parse flags, load state, and **validate** the agent (e.g. `extract`
refuses an agent with no `session_path`); they then return a clear
"not implemented yet" error rather than faking output.

## Layout

```
main.go                     entrypoint → cmd.Execute()
cmd/                        thin Cobra command layer (one file per command)
internal/run/               domain core: registry types + on-disk Store (tested)
scripts/                    spawn-/extract- shell scripts (not wired yet)
.riff/                      per-project run state (gitignored)
  current                   active run name
  runs/<name>/agents.json   the registry
  runs/<name>/log.jsonl     handoff log (written by `send`, read by `show`)
```

`RIFF_HOME` overrides the `.riff` location (used by tests and handy for
throwaway runs). It points directly at the state root, so
`RIFF_HOME=/tmp/riff` writes `/tmp/riff/current` and `/tmp/riff/runs/...`.
`RIFF_DIR` is still accepted as a legacy alias. State shape (`agents.json`):

```json
{
  "run": "debate1",
  "agents": [
    { "name": "1", "kind": "codex", "cwd": "/Users/me/proj", "cmd": "codex",
      "tmux_target": "riff_debate1_1", "session_path": "/Users/me/.codex/sessions/…" }
  ]
}
```

## Try it

```sh
go test ./...
go run . init debate1
go run . agent add 1 --kind codex
go run . agent add 2 --kind claude
go run . bind 1 --session /tmp/codex.jsonl --tmux riff_debate1_1
go run . state
cat .riff/runs/debate1/agents.json
```

For an isolated smoke test, point `RIFF_HOME` at a temp directory and inspect
`$RIFF_HOME/current` plus `$RIFF_HOME/runs/<name>/agents.json`.

Agent names are unique within a run. Adding the same name twice is rejected
intentionally; names like `1` and `2` are valid strings, not positional indexes.

The read-only extract scripts are present for manual experiments, but the Go CLI
does not invoke them yet (see `scripts/README.md`).

## What remains (build order for the next pass)

The design's order is **state → extract → send → spawn → mediator → inspect**.
State and inspect are done; the middle three are where the next pass goes:

1. **Wire `riff extract`** — verify the scripts against real sessions, then dispatch by kind to `scripts/extract-<kind>.sh` with
   the stored `session_path`; implement `--last-n` and `--wait` (poll for the
   file to grow, then go quiet, with `--timeout`).
2. **Wire `riff send`** — the input plumbing (`--text`/`--file`/`-`) and target
   validation are done in `internal/run.ResolveInput`; add the tmux delivery
   (`load-buffer`+`paste-buffer` for multiline, `send-keys` Enter to submit) and
   append a `LogEntry` via `Store.AppendLog` (already implemented + tested).
3. **Verify + wire `riff spawn`** — confirm the `/status` discovery on both tools,
   then have `spawn` run `scripts/spawn-<kind>.sh`, capture its one JSON line, and
   store `tmux_target` + `session_path`.
4. **Mediator** — once the above work, `riff extract 1 --wait | riff send 2 -`
   is the whole handoff; the round-robin loop stays in shell (see the design §6).

Deferred (per the design): `next-turn`, `pass`, an autonomous `run` loop, turn
ledgers/cursors/anchors, and auto-rebind on session rotation.
