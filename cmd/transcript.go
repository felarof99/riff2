package cmd

import (
	"fmt"
	"io"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

func newTranscriptCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "transcript [RUN]",
		Short: "Print appended transcript entries",
		Long:  "Print appended answer entries for the active run, or for RUN when provided.",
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
			entries, err := st.ReadTranscript(r.Run)
			if err != nil {
				return err
			}
			jsonOut, _ := cmd.Flags().GetBool("json")
			if jsonOut {
				return writeJSON(cmd.OutOrStdout(), map[string]any{"run": r.Run, "transcript": entries})
			}
			renderTranscript(cmd.OutOrStdout(), r.Run, entries)
			return nil
		},
	}
	cmd.Flags().Bool("json", false, "output JSON")
	return cmd
}

func renderTranscript(w io.Writer, runName string, entries []run.TranscriptEntry) {
	if len(entries) == 0 {
		fmt.Fprintf(w, "run %q · no transcript entries yet\n", runName)
		return
	}
	fmt.Fprintf(w, "run %q · %d transcript entries\n", runName, len(entries))
	for _, e := range entries {
		fmt.Fprintf(w, "  %s  %s [%s]  (%d bytes)", e.Time, e.Agent, e.Kind, e.Bytes)
		if e.Preview != "" {
			fmt.Fprintf(w, "  %s", e.Preview)
		}
		fmt.Fprintln(w)
	}
}
