// Command riff is a thin CLI for mediated conversations between Claude/Codex
// agents. It tracks a run of named agents, each pinned to a kind, a tmux pane,
// and a native session JSONL; the handoff between agents is a Unix pipe
// (`riff extract 1 | riff send 2 -`). The fiddly, kind-specific work (spawn,
// extract) lives in shell scripts under scripts/; the Go binary stays thin.
package main

import "github.com/felarof01/riff2/cmd"

func main() {
	cmd.Execute()
}
