package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExtractDispatchesAndPassesLastN(t *testing.T) {
	for _, kind := range []string{"codex", "claude"} {
		t.Run(kind, func(t *testing.T) {
			scriptDir := t.TempDir()
			t.Setenv("RIFF_SCRIPTS_DIR", scriptDir)
			writeExtractTestScript(t, scriptDir, "extract-"+kind+".sh", `
printf '%s:%s:%s\n' "`+kind+`" "$1" "$2"
`)
			session := writeExtractSession(t, "session.jsonl", "already done\n")
			c := newExtractTestCLI(t, kind, session)

			out := c.mustRun("", "extract", "1", "--last-n", "3")
			want := fmt.Sprintf("%s:%s:3\n", kind, session)
			if out != want {
				t.Fatalf("extract stdout = %q, want %q", out, want)
			}
		})
	}
}

func TestExtractSurfacesScriptStderrAndExit(t *testing.T) {
	scriptDir := t.TempDir()
	t.Setenv("RIFF_SCRIPTS_DIR", scriptDir)
	writeExtractTestScript(t, scriptDir, "extract-codex.sh", `
echo 'bad json shape' >&2
exit 42
`)
	session := writeExtractSession(t, "session.jsonl", "{}\n")
	c := newExtractTestCLI(t, "codex", session)

	out, _, err := c.run("", "extract", "1")
	if err == nil {
		t.Fatal("extract should fail when script exits non-zero")
	}
	if out != "" {
		t.Fatalf("stdout = %q, want empty", out)
	}
	msg := err.Error()
	if !strings.Contains(msg, "extract-codex.sh failed") || !strings.Contains(msg, "bad json shape") {
		t.Fatalf("error = %q, want script name and stderr", msg)
	}
}

func TestExtractWaitsForMissingFileToAppearGrowAndQuiet(t *testing.T) {
	withFastExtractWait(t)
	scriptDir := t.TempDir()
	t.Setenv("RIFF_SCRIPTS_DIR", scriptDir)
	writeExtractTestScript(t, scriptDir, "extract-codex.sh", `
bytes=$(wc -c < "$1" | tr -d ' ')
printf 'size=%s\n' "$bytes"
`)
	session := filepath.Join(t.TempDir(), "delayed.jsonl")
	c := newExtractTestCLI(t, "codex", session)

	go func() {
		time.Sleep(25 * time.Millisecond)
		_ = os.WriteFile(session, []byte("hello"), 0o644)
	}()

	out := c.mustRun("", "extract", "1", "--wait", "--timeout", "2")
	if out != "size=5\n" {
		t.Fatalf("extract stdout = %q, want file size after wait", out)
	}
}

func TestExtractWaitTimeoutIsClear(t *testing.T) {
	withFastExtractWait(t)
	scriptDir := t.TempDir()
	t.Setenv("RIFF_SCRIPTS_DIR", scriptDir)
	writeExtractTestScript(t, scriptDir, "extract-codex.sh", `
printf 'should not run\n'
`)
	session := filepath.Join(t.TempDir(), "missing.jsonl")
	c := newExtractTestCLI(t, "codex", session)

	out, _, err := c.run("", "extract", "1", "--wait", "--timeout", "1")
	if err == nil {
		t.Fatal("extract --wait should time out when the session file never appears")
	}
	if out != "" {
		t.Fatalf("stdout = %q, want empty", out)
	}
	msg := err.Error()
	if !strings.Contains(msg, "timed out after 1s") || !strings.Contains(msg, session) {
		t.Fatalf("error = %q, want timeout and session path", msg)
	}
}

func TestExtractValidation(t *testing.T) {
	c := newCLI(t)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/proj")

	if _, _, err := c.run("", "extract", "1", "--last-n", "0"); err == nil || !strings.Contains(err.Error(), "--last-n") {
		t.Fatalf("--last-n validation error = %v", err)
	}
	if _, _, err := c.run("", "extract", "1", "--timeout", "0"); err == nil || !strings.Contains(err.Error(), "--timeout") {
		t.Fatalf("--timeout validation error = %v", err)
	}
	if _, _, err := c.run("", "extract", "ghost"); err == nil || !strings.Contains(err.Error(), "no agent") {
		t.Fatalf("missing agent error = %v", err)
	}
	if _, _, err := c.run("", "extract", "1"); err == nil || !strings.Contains(err.Error(), "no session_path") {
		t.Fatalf("missing session_path error = %v", err)
	}
}

func TestExtractMediatorErrorsBeforeScripts(t *testing.T) {
	c := newCLI(t)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "mediator", "--kind", "mediator", "--cwd", "/proj")
	c.mustRun("", "bind", "mediator", "--tmux", "target-mediator")
	t.Setenv("RIFF_SCRIPTS_DIR", t.TempDir())

	_, _, err := c.run("", "extract", "mediator")
	if err == nil {
		t.Fatal("extract mediator should fail")
	}
	if !strings.Contains(err.Error(), "mediator targets do not have native answer JSONL") {
		t.Fatalf("extract mediator error = %v, want no native JSONL guidance", err)
	}
	if strings.Contains(err.Error(), "script") || strings.Contains(err.Error(), "RIFF_SCRIPTS_DIR") {
		t.Fatalf("extract mediator should fail before script resolution, got: %v", err)
	}
}

func newExtractTestCLI(t *testing.T, kind string, sessionPath string) *cli {
	t.Helper()
	c := newCLI(t)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", kind, "--cwd", "/proj")
	c.mustRun("", "bind", "1", "--session", sessionPath)
	return c
}

func writeExtractSession(t *testing.T, name string, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeExtractTestScript(t *testing.T, dir string, name string, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	content := "#!/usr/bin/env sh\nset -eu\n" + strings.TrimLeft(body, "\n")
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func withFastExtractWait(t *testing.T) {
	t.Helper()
	oldPoll := extractPollInterval
	oldQuiet := extractQuietPeriod
	extractPollInterval = 10 * time.Millisecond
	extractQuietPeriod = 30 * time.Millisecond
	t.Cleanup(func() {
		extractPollInterval = oldPoll
		extractQuietPeriod = oldQuiet
	})
}
