package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func newBindCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "bind NAME --session PATH [--tmux TARGET]",
		Short: "Set an agent's session path (and optional tmux target) by hand",
		Long: "Manually bind an agent to its native session JSONL — the escape hatch when\n" +
			"`riff spawn` discovery is unavailable or failed. --tmux sets the pane target\n" +
			"used by `riff send`. A non-existent --session path is allowed (it is only\n" +
			"warned about) so you can bind before the file appears.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			session, _ := cmd.Flags().GetString("session")
			tmux, _ := cmd.Flags().GetString("tmux")
			if session == "" && tmux == "" {
				return fmt.Errorf("nothing to bind: pass --session PATH and/or --tmux TARGET")
			}

			st := openStore()
			r, err := activeRun(st)
			if err != nil {
				return err
			}
			ag, ok := r.Find(name)
			if !ok {
				return fmt.Errorf("no agent %q in run %q; add it with `riff agent add %s --kind ...`", name, r.Run, name)
			}
			if session != "" {
				ag.SessionPath = session
				if _, statErr := os.Stat(session); statErr != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: session path does not exist yet: %s\n", session)
				}
			}
			if tmux != "" {
				ag.TmuxTarget = tmux
			}
			if err := st.Save(r); err != nil {
				return err
			}

			jsonOut, _ := cmd.Flags().GetBool("json")
			if jsonOut {
				return writeJSON(cmd.OutOrStdout(), map[string]any{"ok": true, "run": r.Run, "agent": *ag})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "bound agent %q: tmux_target=%q session_path=%q\n", ag.Name, ag.TmuxTarget, ag.SessionPath)
			return nil
		},
	}
	cmd.Flags().String("session", "", "path to the agent's native session JSONL")
	cmd.Flags().String("tmux", "", "tmux target (pane/session) for `riff send`")
	cmd.Flags().Bool("json", false, "output JSON")
	return cmd
}
