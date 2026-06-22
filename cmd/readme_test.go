package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReadmeDocumentsExplicitDoneSignalWorkflow(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), ".."))
	raw, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(raw)
	for _, want := range []string{
		"riff agent add mediator --kind mediator",
		"riff bind mediator --tmux \"$TMUX_PANE_OR_SESSION\"",
		"riff send mediator --text \"1 done\"",
		"riff extract 1 | riff send 2 -",
	} {
		if !strings.Contains(readme, want) {
			t.Fatalf("README should document %q", want)
		}
	}
}
