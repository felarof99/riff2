package cmd

import (
	"encoding/json"
	"io"

	"github.com/felarof01/riff2/internal/run"
)

// openStore returns the .riff workspace (RIFF_DIR override or <cwd>/.riff).
func openStore() *run.Store {
	return run.Open()
}

// writeJSON prints v as indented JSON, with HTML escaping off so paths stay
// readable. All commands route their --json output through here.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// notImplemented frames a clear, honest "not wired yet" message for the
// extract/send/spawn stubs. detail says what exists and what the next step is.
func notImplemented(what, detail string) error {
	return &notImplementedError{what: what, detail: detail}
}

type notImplementedError struct {
	what   string
	detail string
}

func (e *notImplementedError) Error() string {
	return e.what + " is not implemented yet in this 0→1 scaffold; " + e.detail
}
