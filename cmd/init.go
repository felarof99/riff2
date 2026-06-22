package cmd

import (
	"fmt"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

// defaultRunName is used when `riff init` is called without a name.
const defaultRunName = "default"

func newInitCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init [NAME]",
		Short: "Create a run and mark it active (NAME defaults to \"default\")",
		Long: "Create the run directory under .riff/runs/<NAME> and mark it the active run.\n" +
			"Safe to re-run: an existing run keeps its agents and is simply re-activated.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := defaultRunName
			if len(args) == 1 {
				name = args[0]
			}
			st := openStore()
			r, created, err := st.Init(name)
			if err != nil {
				return err
			}
			jsonOut, _ := cmd.Flags().GetBool("json")
			if jsonOut {
				return writeJSON(cmd.OutOrStdout(), map[string]any{
					"run":     r.Run,
					"dir":     st.AgentsPath(r.Run),
					"created": created,
					"agents":  len(r.Agents),
				})
			}
			if created {
				fmt.Fprintf(cmd.OutOrStdout(), "initialized run %q (active) → %s\n", r.Run, st.AgentsPath(r.Run))
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "using existing run %q (active, %d agents) → %s\n", r.Run, len(r.Agents), st.AgentsPath(r.Run))
			}
			return nil
		},
	}
	cmd.Flags().Bool("json", false, "output JSON")
	return cmd
}

// activeRun is the source of truth used by every command that mutates the
// current run: load whatever run is active, returning a clear error otherwise.
func activeRun(st *run.Store) (*run.Run, error) {
	return st.Load("")
}
