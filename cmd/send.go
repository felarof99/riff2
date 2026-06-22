package cmd

import (
	"fmt"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

func newSendCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "send NAME [--text TEXT | --file FILE | -]",
		Short: "Deliver a prompt to an agent's tmux pane (input plumbing only)",
		Long: "Deliver text to the agent's tmux pane. The payload comes from exactly one of\n" +
			"--text, --file, or a bare - (stdin) — so `riff extract 1 | riff send 2 -` works.\n" +
			"The input is read and validated here; the tmux delivery itself is not wired yet.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			fromStdin := false
			if len(args) == 2 {
				if args[1] != "-" {
					return fmt.Errorf("unexpected argument %q (use - to read stdin)", args[1])
				}
				fromStdin = true
			}

			text, _ := cmd.Flags().GetString("text")
			file, _ := cmd.Flags().GetString("file")
			src := run.InputSource{Text: text, HasText: cmd.Flags().Changed("text"), File: file, Stdin: fromStdin}
			payload, err := run.ResolveInput(src, cmd.InOrStdin())
			if err != nil {
				return err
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
			// Real validation: delivery needs a tmux target.
			if ag.TmuxTarget == "" {
				return fmt.Errorf("agent %q has no tmux_target yet; run `riff bind %s --tmux TARGET` (or `riff spawn %s`) first", name, name, name)
			}

			return notImplemented("send", fmt.Sprintf(
				"resolved %d bytes destined for tmux target %q — wiring the tmux paste+Enter delivery (and the log.jsonl append) is the next step (see README build order)",
				len(payload), ag.TmuxTarget))
		},
	}
	cmd.Flags().String("text", "", "literal text to send")
	cmd.Flags().String("file", "", "read the payload from this file")
	return cmd
}
