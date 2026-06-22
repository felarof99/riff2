# riff

A thin Go CLI for **mediated conversations between Claude/Codex agents**.

`riff` tracks a *run* of named agents — each pinned to a kind
(`claude`/`codex`/`mediator`), a working dir, a launch command, a tmux pane, and
a native session JSONL when that kind has one. The
handoff between two agents can be a Unix pipe:

```sh
riff extract 1 | riff send 2 -
```

The design splits responsibilities: the **Go binary** owns run state, the agent
registry, command dispatch, tmux send transport, transcript appends, and script
invocation; **four shell scripts** own the kind-specific spawn/extract details.
Final answers can be read from the agents' native session JSONLs, or explicitly
appended to the riff transcript when the agent can call the local CLI itself.

See `.llm/260621-1806_session_log_mediator_cli/claude-simplest-final-design.md`
for the full design this scaffold implements.

## Status: simple v1

This is the first usable version of the simple design: state, extract, send, and
spawn are wired and tested. The mediator remains intentionally small: compose the
primitives with a shell pipe.

| Command | What it does | State |
|---|---|---|
| `riff init [NAME]` | Create a run dir, mark it active (NAME defaults to `default`). | ✅ done |
| `riff agent add NAME --kind claude\|codex\|mediator [--cwd DIR] [--cmd CMD]` | Register an agent or mediator target in the active run. | ✅ done |
| `riff bind NAME --session PATH [--tmux TARGET]` | Set an agent's session path / tmux target by hand. | ✅ done |
| `riff state [RUN]` | Show agents, kinds, tmux targets, session paths. | ✅ done |
| `riff show` | Print the active run's handoff log. | ✅ done |
| `riff transcript [RUN]` | Print answers appended to the run transcript. | ✅ done |
| `riff extract NAME [--last-n N] [--wait]` | Print an agent's last answer from its native JSONL. | ✅ done |
| `riff append NAME [ANSWER...\|--text\|--file\|-]` | Append an agent answer directly to the run transcript. | ✅ done |
| `riff send NAME [--text\|--file\|-]` | Deliver a prompt to an agent's tmux pane and log it. | ✅ done |
| `riff spawn NAME` | Launch an agent in tmux and discover/store its session. | ✅ done |

## Layout

```
main.go                     entrypoint → cmd.Execute()
cmd/                        thin Cobra command layer (one file per command)
internal/run/               domain core: registry types + on-disk Store (tested)
scripts/                    kind-specific spawn/extract shell scripts
.riff/                      per-project run state (gitignored)
  current                   active run name
  runs/<name>/agents.json   the registry
  runs/<name>/log.jsonl     handoff log (written by `send`, read by `show`)
  runs/<name>/transcript.jsonl answer log (written by `append`, read by `transcript`)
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
      "tmux_target": "riff_debate1_1", "session_path": "/Users/me/.codex/sessions/…" },
    { "name": "mediator", "kind": "mediator", "cwd": "/Users/me/proj", "cmd": "mediator",
      "tmux_target": "%42", "session_path": "" }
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

## Handoff

After both agents are spawned or bound, the mediator can use the native JSONL
extraction path:

```sh
go run . send 1 --text "Argue for the session-log design."
go run . extract 1 --wait | go run . send 2 -
go run . extract 2 --wait | go run . send 1 -
go run . show
```

When an answering agent can call the local CLI itself, it can append its answer
directly and then send a concise done notification:

```sh
riff send 1 --text 'Answer the question. When done, run: riff append 1 "$ANSWER"; riff send mediator --text "1 done"'
riff transcript
```

`riff send` uses tmux buffers for multiline-safe paste, submits with Enter, and
appends one `log.jsonl` entry after successful delivery. `riff extract` dispatches
to the kind-specific script and can wait for the JSONL file to appear, grow, and
go quiet. `riff append` writes answer text to `transcript.jsonl`, leaving
`log.jsonl` as the send/handoff log. `riff spawn` dispatches to the kind-specific
spawn script and stores the returned `tmux_target` and `session_path`.

For explicit turn completion, add the mediator as a manually bound notification
target and have each answering agent send a done signal when its answer is ready:

```sh
riff init debate1
riff agent add mediator --kind mediator
riff bind mediator --tmux "$TMUX_PANE_OR_SESSION"
riff agent add 1 --kind codex
riff agent add 2 --kind claude
riff spawn 1
riff spawn 2
riff send 1 --text 'Answer the question. When done, run: riff send mediator --text "1 done"'
# mediator receives "1 done" in its pane, then decides the next action:
riff extract 1 | riff send 2 -
```

Mediator targets are notification sinks: `riff send mediator --text "1 done"`
uses one submit Enter, `riff spawn mediator` is rejected because the tmux target
is bound manually, and `riff extract mediator` is rejected because there is no
native answer JSONL to read.

Current live caveat: Claude Code exposes a session UUID in `/status`, so
`riff spawn` can bind the expected JSONL path before the first answer is written.
Codex currently exposes a session UUID but not enough information to construct
the rollout filename before the first real prompt creates it; if Codex spawn
cannot discover a rollout, start/bind the tmux target and then bind the rollout
path after the first prompt.

## Deferred

Deferred per the design: `next-turn`, `pass`, an autonomous `run` loop, turn
ledgers/cursors/anchors, and auto-rebind on session rotation.
