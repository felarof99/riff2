package cmd

import (
	"fmt"
	"io"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

func newShowCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Print the active run's handoff log (what was sent, and to whom)",
		Long: "Print the action log of the active run — one line per `riff send`, in order.\n" +
			"The actual answers always live in the agents' session JSONLs; this is just\n" +
			"the order of handoffs. Empty until `riff send` records anything.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st := openStore()
			r, err := activeRun(st)
			if err != nil {
				return err
			}
			entries, err := st.ReadLog(r.Run)
			if err != nil {
				return err
			}
			jsonOut, _ := cmd.Flags().GetBool("json")
			if jsonOut {
				return writeJSON(cmd.OutOrStdout(), map[string]any{"run": r.Run, "log": entries})
			}
			renderLog(cmd.OutOrStdout(), r.Run, entries)
			return nil
		},
	}
	cmd.Flags().Bool("json", false, "output JSON")
	return cmd
}

// renderLog writes the human view of a run's handoff log.
func renderLog(w io.Writer, runName string, entries []run.LogEntry) {
	if len(entries) == 0 {
		fmt.Fprintf(w, "run %q · no handoffs logged yet\n", runName)
		return
	}
	fmt.Fprintf(w, "run %q · %d handoffs\n", runName, len(entries))
	for _, e := range entries {
		from := e.From
		if from == "" {
			from = "-"
		}
		fmt.Fprintf(w, "  %s  %s → %s  (%d bytes)", e.Time, from, e.To, e.Bytes)
		if e.Preview != "" {
			fmt.Fprintf(w, "  %s", e.Preview)
		}
		fmt.Fprintln(w)
	}
}
