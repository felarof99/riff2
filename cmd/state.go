package cmd

import (
	"fmt"
	"io"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

func newStateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "state [RUN]",
		Short: "Show the run's agents, kinds, tmux targets, and session paths",
		Long:  "Print the active run (or the named RUN): every agent with its kind, cwd, cmd,\ntmux target, and session path. tmux/session are shown as \"-\" until bound.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			st := openStore()
			r, err := st.Load(name)
			if err != nil {
				return err
			}
			jsonOut, _ := cmd.Flags().GetBool("json")
			if jsonOut {
				return writeJSON(cmd.OutOrStdout(), r)
			}
			renderState(cmd.OutOrStdout(), r)
			return nil
		},
	}
	cmd.Flags().Bool("json", false, "output JSON")
	return cmd
}

// renderState writes the compact human view of a run. Pure (writer + value) so
// it is straightforward to test.
func renderState(w io.Writer, r *run.Run) {
	fmt.Fprintf(w, "run %q · %d agents\n", r.Run, len(r.Agents))
	if len(r.Agents) == 0 {
		fmt.Fprintln(w, "  (no agents — add one with `riff agent add NAME --kind claude|codex`)")
		return
	}
	for _, a := range r.Agents {
		fmt.Fprintf(w, "  %s  kind=%-6s tmux=%s  session=%s\n",
			a.Name, a.Kind, dash(a.TmuxTarget), dash(a.SessionPath))
	}
}

// dash renders an empty field as "-" for readability.
func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
