package cmd

import (
	"fmt"
	"strings"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

func newAppendCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "append NAME [ANSWER...]",
		Short: "Append an agent answer to the active run transcript",
		Long: "Append answer text to the active run transcript. The answer comes from\n" +
			"exactly one of positional ANSWER words, --text, --file, or a bare - (stdin).",
		Args: cobra.MinimumNArgs(1),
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

			payload, err := resolveAppendPayload(cmd, args[1:])
			if err != nil {
				return err
			}
			if err := st.AppendTranscript(r.Run, run.TranscriptEntry{
				Agent:   ag.Name,
				Kind:    ag.Kind,
				Source:  "append",
				Bytes:   len(payload),
				Preview: run.Preview(payload, 80),
				Text:    payload,
			}); err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "appended %d bytes from %q\n", len(payload), ag.Name)
			return nil
		},
	}
	cmd.Flags().String("text", "", "literal answer text to append")
	cmd.Flags().String("file", "", "read the answer from this file")
	return cmd
}

func resolveAppendPayload(cmd *cobra.Command, answer []string) (string, error) {
	fromStdin := len(answer) == 1 && answer[0] == "-"
	positional := ""
	if len(answer) > 0 && !fromStdin {
		positional = strings.Join(answer, " ")
	}
	text, _ := cmd.Flags().GetString("text")
	file, _ := cmd.Flags().GetString("file")
	fileChanged := cmd.Flags().Changed("file")

	sources := 0
	if positional != "" {
		sources++
	}
	if cmd.Flags().Changed("text") {
		sources++
	}
	if fileChanged {
		sources++
	}
	if fromStdin {
		sources++
	}
	switch {
	case sources == 0:
		return "", fmt.Errorf("no input given: pass ANSWER, --text, --file, or - (stdin)")
	case sources > 1:
		return "", fmt.Errorf("choose exactly one input source: ANSWER, --text, --file, or - (stdin)")
	}

	if positional != "" {
		return positional, nil
	}
	if fileChanged && file == "" {
		return "", fmt.Errorf("--file requires a path")
	}
	return run.ResolveInput(run.InputSource{Text: text, HasText: cmd.Flags().Changed("text"), File: file, Stdin: fromStdin}, cmd.InOrStdin())
}
