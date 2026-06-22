// Package cmd wires the riff CLI surface onto the run domain package. Commands
// are thin: parse flags, call internal/run, render. The tree is built by
// newRootCmd so each test gets fresh flag state.
package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// newRootCmd builds the full command tree. Execute and the tests both call this
// so command/flag state never leaks between invocations.
func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "riff",
		Short: "riff — mediate conversations between Claude/Codex agents",
		Long: "riff is a thin CLI for mediated conversations between Claude/Codex agents.\n\n" +
			"It tracks a run of named agents, each pinned to a kind, a tmux pane, and a\n" +
			"native session JSONL. The handoff is a Unix pipe: `riff extract 1 | riff send 2 -`.\n\n" +
			"Typical setup:\n" +
			"  riff init debate1\n" +
			"  riff agent add 1 --kind codex\n" +
			"  riff agent add 2 --kind claude\n" +
			"  riff bind 1 --session /path/to/session.jsonl --tmux riff_debate1_1\n" +
			"  riff state",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true // agent-first CLI: drop cobra's `completion`
	root.SetHelpCommand(&cobra.Command{Hidden: true})

	root.AddCommand(
		newInitCmd(),
		newAgentCmd(),
		newBindCmd(),
		newStateCmd(),
		newShowCmd(),
		newTranscriptCmd(),
		newExtractCmd(),
		newAppendCmd(),
		newSendCmd(),
		newSpawnCmd(),
	)
	return root
}

// Execute runs the CLI, printing errors to stderr and exiting non-zero on failure.
func Execute() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
