package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSendReadsEachInputSource(t *testing.T) {
	for _, tc := range []struct {
		name    string
		stdin   string
		args    func(*testing.T) []string
		payload string
	}{
		{
			name:    "text",
			args:    func(t *testing.T) []string { return []string{"--text", "hello from flag"} },
			payload: "hello from flag",
		},
		{
			name: "file",
			args: func(t *testing.T) []string {
				p := filepath.Join(t.TempDir(), "payload.txt")
				if err := os.WriteFile(p, []byte("hello from file\nline 2"), 0o644); err != nil {
					t.Fatal(err)
				}
				return []string{"--file", p}
			},
			payload: "hello from file\nline 2",
		},
		{
			name:    "stdin",
			stdin:   "hello from stdin\nline 2",
			args:    func(t *testing.T) []string { return []string{"-"} },
			payload: "hello from stdin\nline 2",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCLI(t)
			fake := newFakeTmux(t)
			t.Setenv("RIFF_TMUX_BIN", fake.bin)
			bindAgentForSend(t, c, "target-1")

			args := append([]string{"send", "1"}, tc.args(t)...)
			out := c.mustRun(tc.stdin, args...)
			if !strings.Contains(out, "sent ") || !strings.Contains(out, " to \"1\"") {
				t.Fatalf("send output: %q", out)
			}
			if got := fake.payload(t); got != tc.payload {
				t.Fatalf("payload = %q, want %q", got, tc.payload)
			}
		})
	}
}

func TestSendUsesTmuxBufferPasteAndEnter(t *testing.T) {
	c := newCLI(t)
	fake := newFakeTmux(t)
	t.Setenv("RIFF_TMUX_BIN", fake.bin)
	bindAgentForSend(t, c, "target-1")

	c.mustRun("", "send", "1", "--text", "hello tmux")

	calls := fake.calls(t)
	if len(calls) != 5 {
		t.Fatalf("tmux calls = %v, want load/paste/send/send/delete", calls)
	}
	if !strings.HasPrefix(calls[0], "load-buffer -b riff-send-") || !strings.HasSuffix(calls[0], " -") {
		t.Errorf("load-buffer call = %q", calls[0])
	}
	if !strings.HasPrefix(calls[1], "paste-buffer -b riff-send-") || !strings.HasSuffix(calls[1], " -t target-1") {
		t.Errorf("paste-buffer call = %q", calls[1])
	}
	if calls[2] != "send-keys -t target-1 Enter" {
		t.Errorf("send-keys call = %q", calls[2])
	}
	if calls[3] != "send-keys -t target-1 Enter" {
		t.Errorf("second send-keys call = %q", calls[3])
	}
	if !strings.HasPrefix(calls[4], "delete-buffer -b riff-send-") {
		t.Errorf("delete-buffer call = %q", calls[4])
	}
}

func TestSendClaudeUsesSingleSubmitEnter(t *testing.T) {
	c := newCLI(t)
	fake := newFakeTmux(t)
	t.Setenv("RIFF_TMUX_BIN", fake.bin)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "claude", "--cwd", "/proj")
	c.mustRun("", "bind", "1", "--session", "/tmp/claude.jsonl", "--tmux", "target-1")

	c.mustRun("", "send", "1", "--text", "hello claude")

	calls := fake.calls(t)
	sendKeys := 0
	for _, call := range calls {
		if call == "send-keys -t target-1 Enter" {
			sendKeys++
		}
	}
	if sendKeys != 1 {
		t.Fatalf("Claude submit Enter calls = %d, calls=%v", sendKeys, calls)
	}
}

func TestSendMediatorUsesSingleSubmitEnter(t *testing.T) {
	c := newCLI(t)
	fake := newFakeTmux(t)
	t.Setenv("RIFF_TMUX_BIN", fake.bin)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "mediator", "--kind", "mediator", "--cwd", "/proj")
	c.mustRun("", "bind", "mediator", "--tmux", "target-mediator")

	c.mustRun("", "send", "mediator", "--text", "1 done answering")

	calls := fake.calls(t)
	sendKeys := 0
	for _, call := range calls {
		if call == "send-keys -t target-mediator Enter" {
			sendKeys++
		}
	}
	if sendKeys != 1 {
		t.Fatalf("mediator submit Enter calls = %d, calls=%v", sendKeys, calls)
	}
}

func TestSendAppendsLogAfterSuccessfulDelivery(t *testing.T) {
	c := newCLI(t)
	fake := newFakeTmux(t)
	t.Setenv("RIFF_TMUX_BIN", fake.bin)
	bindAgentForSend(t, c, "target-1")

	c.mustRun("", "send", "1", "--text", "hello\nfrom log")

	raw, err := os.ReadFile(filepath.Join(c.riffDir(), "runs", "debate1", "log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("log lines = %d, want 1: %q", len(lines), raw)
	}
	var entry struct {
		To      string `json:"to"`
		From    string `json:"from"`
		Bytes   int    `json:"bytes"`
		Preview string `json:"preview"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatalf("invalid log entry: %v\n%s", err, lines[0])
	}
	if entry.To != "1" || entry.From != "" || entry.Bytes != len("hello\nfrom log") || entry.Preview != "hello from log" {
		t.Fatalf("log entry = %+v", entry)
	}
}

func TestSendDoesNotAppendLogWhenTmuxFails(t *testing.T) {
	c := newCLI(t)
	fake := newFakeTmux(t)
	t.Setenv("RIFF_TMUX_BIN", fake.bin)
	t.Setenv("RIFF_FAKE_TMUX_FAIL", "paste-buffer")
	bindAgentForSend(t, c, "target-1")

	_, _, err := c.run("", "send", "1", "--text", "will fail")
	if err == nil || !strings.Contains(err.Error(), "tmux paste-buffer failed") {
		t.Fatalf("send error = %v, want paste-buffer failure", err)
	}
	if _, err := os.Stat(filepath.Join(c.riffDir(), "runs", "debate1", "log.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("log should not exist after failed delivery, stat err=%v", err)
	}
}

func TestSendWithoutTmuxTargetErrorsBeforeTryingTmux(t *testing.T) {
	c := newCLI(t)
	fake := newFakeTmux(t)
	t.Setenv("RIFF_TMUX_BIN", fake.bin)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/proj")

	_, _, err := c.run("", "send", "1", "--text", "hi")
	if err == nil || !strings.Contains(err.Error(), "no tmux_target") {
		t.Fatalf("send error = %v, want missing tmux_target", err)
	}
	if calls := fake.calls(t); len(calls) != 0 {
		t.Fatalf("tmux should not have been called, got %v", calls)
	}
}

func bindAgentForSend(t *testing.T, c *cli, target string) {
	t.Helper()
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/proj")
	c.mustRun("", "bind", "1", "--session", "/tmp/codex.jsonl", "--tmux", target)
}

type fakeTmux struct {
	bin         string
	log         string
	payloadPath string
}

func newFakeTmux(t *testing.T) fakeTmux {
	t.Helper()
	dir := t.TempDir()
	f := fakeTmux{
		bin:         filepath.Join(dir, "tmux"),
		log:         filepath.Join(dir, "calls.log"),
		payloadPath: filepath.Join(dir, "payload.txt"),
	}
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$RIFF_FAKE_TMUX_LOG"
if [ "$RIFF_FAKE_TMUX_FAIL" = "$1" ]; then
  echo "fake $1 failure" >&2
  exit 9
fi
if [ "$1" = "load-buffer" ]; then
  cat > "$RIFF_FAKE_TMUX_PAYLOAD"
fi
exit 0
`
	if err := os.WriteFile(f.bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RIFF_FAKE_TMUX_LOG", f.log)
	t.Setenv("RIFF_FAKE_TMUX_PAYLOAD", f.payloadPath)
	t.Setenv("RIFF_FAKE_TMUX_FAIL", "")
	return f
}

func (f fakeTmux) calls(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(f.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

func (f fakeTmux) payload(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(f.payloadPath)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
