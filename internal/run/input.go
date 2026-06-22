package run

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// InputSource describes where `riff send` should read its payload from. Exactly
// one of the three must be selected.
type InputSource struct {
	Text    string // --text VALUE (used when HasText is true)
	HasText bool
	File    string // --file PATH
	Stdin   bool   // the bare "-" argument
}

// ResolveInput reads the send payload from whichever single source is selected,
// returning an error if zero or more than one source is given. stdin is the
// reader to use for the "-" case (injectable for tests).
func ResolveInput(src InputSource, stdin io.Reader) (string, error) {
	n := 0
	if src.HasText {
		n++
	}
	if src.File != "" {
		n++
	}
	if src.Stdin {
		n++
	}
	switch {
	case n == 0:
		return "", fmt.Errorf("no input given: pass --text, --file, or - (stdin)")
	case n > 1:
		return "", fmt.Errorf("choose exactly one input source: --text, --file, or - (stdin)")
	}

	switch {
	case src.HasText:
		return src.Text, nil
	case src.File != "":
		data, err := os.ReadFile(src.File)
		if err != nil {
			return "", fmt.Errorf("reading --file: %w", err)
		}
		return string(data), nil
	default: // stdin
		data, err := io.ReadAll(stdin)
		if err != nil {
			return "", fmt.Errorf("reading stdin: %w", err)
		}
		return string(data), nil
	}
}

// Preview collapses text to a single short line for log/listing display.
func Preview(text string, max int) string {
	s := strings.TrimSpace(text)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.Join(strings.Fields(s), " ")
	if max > 0 && len(s) > max {
		return s[:max-1] + "…"
	}
	return s
}
