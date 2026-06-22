package cmd

import (
	"fmt"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

func newSpawnCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "spawn NAME",
		Short: "Launch an agent in tmux and discover its session (not yet wired)",
		Long: "Planned: run scripts/spawn-<kind>.sh to start the agent in tmux, do the\n" +
			"/status dance, discover the native session JSONL, and store tmux_target +\n" +
			"session_path. Blocks ~60s. Not wired yet — use `riff bind` meanwhile.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			st := openStore()
			r, err := activeRun(st)
			if err != nil {
				return err
			}
			ag, ok := r.Find(name)
			if !ok {
				return fmt.Errorf("no agent %q in run %q", name, r.Run)
			}
			target := run.TmuxTarget(r.Run, ag.Name)
			script := run.ScriptName("spawn", ag.Kind)
			return notImplemented("spawn", fmt.Sprintf(
				"would launch kind %s via scripts/%s (cmd=%q, cwd=%s) into tmux session %q. "+
					"For now, start the agent yourself and run `riff bind %s --session PATH --tmux %s`",
				ag.Kind, script, ag.Cmd, ag.Cwd, target, name, target))
		},
	}
	return cmd
}
