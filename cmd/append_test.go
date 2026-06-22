package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/felarof01/riff2/internal/run"
)

func TestAppendPositionalWritesTranscript(t *testing.T) {
	c := newCLI(t)
	addAgentForAppend(t, c)

	out := c.mustRun("", "append", "1", "hello", "world")
	if !strings.Contains(out, "appended 11 bytes from \"1\"") {
		t.Fatalf("append output: %q", out)
	}

	entries := readTranscriptFile(t, c)
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.Time == "" {
		t.Fatal("entry time should be stamped")
	}
	if entry.Agent != "1" || entry.Kind != run.KindCodex || entry.Source != "append" {
		t.Fatalf("entry identity wrong: %+v", entry)
	}
	if entry.Bytes != len("hello world") || entry.Preview != "hello world" || entry.Text != "hello world" {
		t.Fatalf("entry content wrong: %+v", entry)
	}
}

func TestAppendReadsEachInputSource(t *testing.T) {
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
				p := filepath.Join(t.TempDir(), "answer.txt")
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
			addAgentForAppend(t, c)

			args := append([]string{"append", "1"}, tc.args(t)...)
			c.mustRun(tc.stdin, args...)

			entries := readTranscriptFile(t, c)
			if len(entries) != 1 {
				t.Fatalf("entries = %d, want 1", len(entries))
			}
			if got := entries[0].Text; got != tc.payload {
				t.Fatalf("text = %q, want %q", got, tc.payload)
			}
		})
	}
}

func TestAppendRejectsMultipleInputSources(t *testing.T) {
	c := newCLI(t)
	addAgentForAppend(t, c)

	_, _, err := c.run("", "append", "1", "hello", "--text", "from flag")
	if err == nil || !strings.Contains(err.Error(), "choose exactly one input source") {
		t.Fatalf("append error = %v, want multiple-source rejection", err)
	}
	if _, statErr := os.Stat(filepath.Join(c.riffDir(), "runs", "debate1", "transcript.jsonl")); !os.IsNotExist(statErr) {
		t.Fatalf("transcript should not exist after rejected append, stat err=%v", statErr)
	}
}

func TestAppendCountsEmptyFileFlagAsInputSource(t *testing.T) {
	c := newCLI(t)
	addAgentForAppend(t, c)

	_, _, err := c.run("", "append", "1", "--file", "", "--text", "from flag")
	if err == nil || !strings.Contains(err.Error(), "choose exactly one input source") {
		t.Fatalf("append error = %v, want multiple-source rejection", err)
	}
	_, _, err = c.run("", "append", "1", "--file", "")
	if err == nil || !strings.Contains(err.Error(), "--file requires a path") {
		t.Fatalf("append error = %v, want empty file path rejection", err)
	}
	if _, statErr := os.Stat(filepath.Join(c.riffDir(), "runs", "debate1", "transcript.jsonl")); !os.IsNotExist(statErr) {
		t.Fatalf("transcript should not exist after rejected append, stat err=%v", statErr)
	}
}

func TestAppendRejectsUnknownAgent(t *testing.T) {
	c := newCLI(t)
	addAgentForAppend(t, c)

	_, _, err := c.run("", "append", "ghost", "--text", "hello")
	if err == nil || !strings.Contains(err.Error(), "no agent \"ghost\"") {
		t.Fatalf("append error = %v, want unknown-agent rejection", err)
	}
	if _, statErr := os.Stat(filepath.Join(c.riffDir(), "runs", "debate1", "transcript.jsonl")); !os.IsNotExist(statErr) {
		t.Fatalf("transcript should not exist after unknown-agent append, stat err=%v", statErr)
	}
}

func TestTranscriptReaderHumanAndJSON(t *testing.T) {
	c := newCLI(t)
	addAgentForAppend(t, c)
	c.mustRun("", "append", "1", "--text", "hello\nfrom transcript")

	out := c.mustRun("", "transcript")
	if !strings.Contains(out, "run \"debate1\" · 1 transcript entries") || !strings.Contains(out, "1 [codex]") || !strings.Contains(out, "hello from transcript") {
		t.Fatalf("transcript output: %q", out)
	}

	out = c.mustRun("", "transcript", "--json")
	var payload struct {
		Run        string                `json:"run"`
		Transcript []run.TranscriptEntry `json:"transcript"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("transcript --json invalid: %v\n%s", err, out)
	}
	if payload.Run != "debate1" || len(payload.Transcript) != 1 || payload.Transcript[0].Text != "hello\nfrom transcript" {
		t.Fatalf("transcript json wrong: %+v", payload)
	}
}

func addAgentForAppend(t *testing.T, c *cli) {
	t.Helper()
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/proj")
}

func readTranscriptFile(t *testing.T, c *cli) []run.TranscriptEntry {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(c.riffDir(), "runs", "debate1", "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	entries := make([]run.TranscriptEntry, 0, len(lines))
	for _, line := range lines {
		var entry run.TranscriptEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("invalid transcript entry: %v\n%s", err, line)
		}
		entries = append(entries, entry)
	}
	return entries
}
