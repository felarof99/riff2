package cmd

import (
	"fmt"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

func newExtractCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "extract NAME [--last-n N] [--wait]",
		Short: "Print an agent's last answer from its session JSONL (not yet wired)",
		Long: "Extract the last message (or last N) from the agent's native session JSONL.\n" +
			"Planned: dispatch by kind to scripts/extract-<kind>.sh with the stored path;\n" +
			"--wait blocks until the session file grows then goes quiet. Not wired yet.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			lastN, _ := cmd.Flags().GetInt("last-n")
			wait, _ := cmd.Flags().GetBool("wait")
			timeout, _ := cmd.Flags().GetInt("timeout")
			if lastN < 1 {
				return fmt.Errorf("--last-n must be >= 1")
			}
			if timeout < 1 {
				return fmt.Errorf("--timeout must be >= 1")
			}

			st := openStore()
			r, err := activeRun(st)
			if err != nil {
				return err
			}
			ag, ok := r.Find(name)
			if !ok {
				return fmt.Errorf("no agent %q in run %q", name, r.Run)
			}
			// Real validation, not a stub: extraction needs a bound session file.
			if ag.SessionPath == "" {
				return fmt.Errorf("agent %q has no session_path yet; run `riff bind %s --session PATH` (or `riff spawn %s`) first", name, name, name)
			}

			script := run.ScriptName("extract", ag.Kind)
			return notImplemented("extract", fmt.Sprintf(
				"agent %q (kind %s) is bound to %s — wiring scripts/%s (last-n=%d, wait=%t, timeout=%ds) is the next step (see README build order)",
				name, ag.Kind, ag.SessionPath, script, lastN, wait, timeout))
		},
	}
	cmd.Flags().Int("last-n", 1, "number of trailing messages to print")
	cmd.Flags().Bool("wait", false, "wait until the agent finishes writing, then extract")
	cmd.Flags().Int("timeout", 120, "seconds to wait for output under --wait")
	return cmd
}
