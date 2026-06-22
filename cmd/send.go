package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

func newSendCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "send NAME [--text TEXT | --file FILE | -]",
		Short: "Deliver a prompt to an agent's tmux pane",
		Long: "Deliver text to the agent's tmux pane. The payload comes from exactly one of\n" +
			"--text, --file, or a bare - (stdin) — so `riff extract 1 | riff send 2 -` works.\n" +
			"Payloads are pasted through a temporary tmux buffer and submitted with Enter.",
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

			text, _ := cmd.Flags().GetString("text")
			file, _ := cmd.Flags().GetString("file")
			src := run.InputSource{Text: text, HasText: cmd.Flags().Changed("text"), File: file, Stdin: fromStdin}
			payload, err := run.ResolveInput(src, cmd.InOrStdin())
			if err != nil {
				return err
			}

			if err := deliverToTmux(ag.Kind, ag.TmuxTarget, payload); err != nil {
				return err
			}
			if err := st.AppendLog(r.Run, run.LogEntry{
				To:      ag.Name,
				Bytes:   len(payload),
				Preview: run.Preview(payload, 80),
			}); err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "sent %d bytes to %q\n", len(payload), ag.Name)
			return nil
		},
	}
	cmd.Flags().String("text", "", "literal text to send")
	cmd.Flags().String("file", "", "read the payload from this file")
	return cmd
}

func deliverToTmux(kind, target, payload string) error {
	tmux, err := resolveTmuxBin()
	if err != nil {
		return err
	}

	if payload != "" {
		buffer := tmuxBufferName()
		loaded := false
		if err := runTmux(tmux, payload, "load-buffer", "-b", buffer, "-"); err != nil {
			return err
		}
		loaded = true
		defer func() {
			if loaded {
				_ = runTmux(tmux, "", "delete-buffer", "-b", buffer)
			}
		}()
		if err := runTmux(tmux, "", "paste-buffer", "-b", buffer, "-t", target); err != nil {
			return err
		}
	}

	if err := runTmux(tmux, "", "send-keys", "-t", target, "Enter"); err != nil {
		return err
	}
	if kind == run.KindCodex {
		time.Sleep(250 * time.Millisecond)
		return runTmux(tmux, "", "send-keys", "-t", target, "Enter")
	}
	return nil
}

func resolveTmuxBin() (string, error) {
	bin := strings.TrimSpace(os.Getenv("RIFF_TMUX_BIN"))
	if bin == "" {
		bin = "tmux"
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		return "", fmt.Errorf("tmux binary %q not found; install tmux or set RIFF_TMUX_BIN: %w", bin, err)
	}
	return path, nil
}

func tmuxBufferName() string {
	return fmt.Sprintf("riff-send-%d-%d", os.Getpid(), time.Now().UnixNano())
}

func runTmux(tmux, stdin string, args ...string) error {
	c := exec.Command(tmux, args...)
	if stdin != "" {
		c.Stdin = strings.NewReader(stdin)
	}
	out, err := c.CombinedOutput()
	if err == nil {
		return nil
	}
	detail := strings.TrimSpace(string(out))
	if detail != "" {
		return fmt.Errorf("tmux %s failed: %w: %s", args[0], err, detail)
	}
	return fmt.Errorf("tmux %s failed: %w", args[0], err)
}
