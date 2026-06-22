package cmd

import (
	"fmt"
	"os"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

func newAgentCmd() *cobra.Command {
	agent := &cobra.Command{
		Use:   "agent",
		Short: "Manage agents in the active run",
	}
	agent.AddCommand(newAgentAddCmd())
	return agent
}

func newAgentAddCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add NAME --kind claude|codex|mediator [--cwd DIR] [--cmd CMD]",
		Short: "Register an agent by name and kind in the active run",
		Long: "Register an agent in the active run. NAME is any string (numeric names\n" +
			"like \"1\" are fine). --cwd defaults to the current directory; --cmd defaults\n" +
			"to the kind. tmux_target and session_path stay empty until `riff bind`/`spawn`.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := run.ValidateAgentName(name); err != nil {
				return err
			}

			kindFlag, _ := cmd.Flags().GetString("kind")
			if kindFlag == "" {
				return fmt.Errorf("--kind is required (claude, codex, or mediator)")
			}
			kind, err := run.ValidateKind(kindFlag)
			if err != nil {
				return err
			}

			cwd, _ := cmd.Flags().GetString("cwd")
			if cwd == "" {
				if cwd, err = os.Getwd(); err != nil {
					return fmt.Errorf("resolving current directory for --cwd: %w", err)
				}
			}
			command, _ := cmd.Flags().GetString("cmd")
			if command == "" {
				command = kind // default the launch command to the kind name
			}

			st := openStore()
			r, err := activeRun(st)
			if err != nil {
				return err
			}
			a := run.Agent{Name: name, Kind: kind, Cwd: cwd, Cmd: command}
			if err := r.Add(a); err != nil {
				return err
			}
			if err := st.Save(r); err != nil {
				return err
			}

			jsonOut, _ := cmd.Flags().GetBool("json")
			if jsonOut {
				return writeJSON(cmd.OutOrStdout(), map[string]any{"ok": true, "run": r.Run, "agent": a})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "added agent %q (kind=%s, cwd=%s, cmd=%s) to run %q\n", a.Name, a.Kind, a.Cwd, a.Cmd, r.Run)
			return nil
		},
	}
	cmd.Flags().String("kind", "", "agent kind: claude, codex, or mediator (required)")
	cmd.Flags().String("cwd", "", "working directory (default: current directory)")
	cmd.Flags().String("cmd", "", "launch command (default: the kind)")
	cmd.Flags().Bool("json", false, "output JSON")
	return cmd
}
