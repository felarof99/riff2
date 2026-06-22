package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cli drives the real command tree with a fresh RIFF_DIR, returning stdout,
// stderr, and the error. A fresh root per call keeps flag state from leaking.
type cli struct{ t *testing.T }

func newCLI(t *testing.T) *cli {
	t.Helper()
	t.Setenv("RIFF_HOME", t.TempDir())
	t.Setenv("RIFF_DIR", "")
	return &cli{t: t}
}

func (c *cli) run(stdin string, args ...string) (string, string, error) {
	c.t.Helper()
	root := newRootCmd()
	var out, errBuf bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errBuf)
	root.SetIn(strings.NewReader(stdin))
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), errBuf.String(), err
}

// mustRun fails the test if the command errors.
func (c *cli) mustRun(stdin string, args ...string) string {
	c.t.Helper()
	out, errBuf, err := c.run(stdin, args...)
	if err != nil {
		c.t.Fatalf("riff %s: unexpected error: %v\nstderr: %s", strings.Join(args, " "), err, errBuf)
	}
	return out
}

func (c *cli) riffDir() string { return os.Getenv("RIFF_HOME") }

func withWorkingDir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(old); err != nil {
			t.Fatalf("restore working directory: %v", err)
		}
	})
}

func withScriptExecutablePath(t *testing.T, path string) {
	t.Helper()
	old := scriptExecutablePath
	scriptExecutablePath = func() (string, error) {
		return path, nil
	}
	t.Cleanup(func() {
		scriptExecutablePath = old
	})
}

func withScriptSourceFilePath(t *testing.T, path string) {
	t.Helper()
	old := scriptSourceFilePath
	scriptSourceFilePath = func() (string, bool) {
		return path, true
	}
	t.Cleanup(func() {
		scriptSourceFilePath = old
	})
}

func withScriptStat(t *testing.T, stat func(string) (os.FileInfo, error)) {
	t.Helper()
	old := scriptStat
	scriptStat = stat
	t.Cleanup(func() {
		scriptStat = old
	})
}

func TestCLIHappyPath(t *testing.T) {
	c := newCLI(t)

	out := c.mustRun("", "init", "debate1")
	if !strings.Contains(out, "initialized run \"debate1\"") {
		t.Errorf("init output: %q", out)
	}

	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/proj")
	c.mustRun("", "agent", "add", "2", "--kind", "claude", "--cwd", "/proj")

	// agents.json must match the documented shape.
	raw, err := os.ReadFile(filepath.Join(c.riffDir(), "runs", "debate1", "agents.json"))
	if err != nil {
		t.Fatal(err)
	}
	var probe struct {
		Run    string                   `json:"run"`
		Agents []map[string]interface{} `json:"agents"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatalf("agents.json invalid: %v\n%s", err, raw)
	}
	if probe.Run != "debate1" || len(probe.Agents) != 2 {
		t.Fatalf("unexpected registry: %+v", probe)
	}
	if probe.Agents[0]["name"] != "1" || probe.Agents[0]["kind"] != "codex" || probe.Agents[0]["cmd"] != "codex" {
		t.Errorf("agent 0 wrong: %+v", probe.Agents[0])
	}
	if probe.Agents[1]["cmd"] != "claude" {
		t.Errorf("agent 2 cmd should default to kind, got %v", probe.Agents[1]["cmd"])
	}

	// bind agent 1 to a (non-existent) session — should warn to stderr, succeed.
	out, errBuf, err := c.run("", "bind", "1", "--session", "/tmp/codex.jsonl", "--tmux", "riff_debate1_1")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	if !strings.Contains(out, "bound agent \"1\"") {
		t.Errorf("bind stdout: %q", out)
	}
	if !strings.Contains(errBuf, "does not exist yet") {
		t.Errorf("bind should warn about missing session on stderr, got: %q", errBuf)
	}

	// state shows both agents, agent 1 bound, agent 2 not.
	out = c.mustRun("", "state")
	if !strings.Contains(out, "run \"debate1\" · 2 agents") {
		t.Errorf("state header missing: %q", out)
	}
	if !strings.Contains(out, "riff_debate1_1") {
		t.Errorf("state should show bound tmux target: %q", out)
	}

	// show: nothing logged yet.
	out = c.mustRun("", "show")
	if !strings.Contains(out, "no handoffs logged yet") {
		t.Errorf("show output: %q", out)
	}
}

func TestCLIStateJSON(t *testing.T) {
	c := newCLI(t)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/proj")

	out := c.mustRun("", "state", "--json")
	var r struct {
		Run    string `json:"run"`
		Agents []struct {
			Name        string `json:"name"`
			Kind        string `json:"kind"`
			TmuxTarget  string `json:"tmux_target"`
			SessionPath string `json:"session_path"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("state --json invalid: %v\n%s", err, out)
	}
	if r.Run != "debate1" || len(r.Agents) != 1 || r.Agents[0].Name != "1" {
		t.Errorf("unexpected state json: %+v", r)
	}
	// Unbound fields present as empty strings (stable shape), not absent.
	if r.Agents[0].TmuxTarget != "" || r.Agents[0].SessionPath != "" {
		t.Errorf("unbound fields should be empty: %+v", r.Agents[0])
	}
}

func TestCLIInitDefaultName(t *testing.T) {
	c := newCLI(t)
	out := c.mustRun("", "init")
	if !strings.Contains(out, "\"default\"") {
		t.Errorf("init with no name should use \"default\": %q", out)
	}
}

func TestCLIValidationErrors(t *testing.T) {
	c := newCLI(t)

	// Commands needing an active run fail clearly before init.
	for _, args := range [][]string{
		{"state"},
		{"show"},
		{"transcript"},
		{"agent", "add", "1", "--kind", "codex", "--cwd", "/proj"},
		{"extract", "1"},
		{"append", "1", "--text", "hi"},
		{"send", "1", "--text", "hi"},
		{"spawn", "1"},
	} {
		_, _, err := c.run("", args...)
		if err == nil || !strings.Contains(err.Error(), "no active run") {
			t.Errorf("riff %s before init: got %v, want clear active-run error", strings.Join(args, " "), err)
		}
	}

	c.mustRun("", "init", "debate1")

	// Bad kind.
	if _, _, err := c.run("", "agent", "add", "x", "--kind", "gpt", "--cwd", "/proj"); err == nil || !strings.Contains(err.Error(), "invalid kind") {
		t.Errorf("bad kind should error clearly, got: %v", err)
	}
	// Missing kind.
	if _, _, err := c.run("", "agent", "add", "x", "--cwd", "/proj"); err == nil {
		t.Error("missing kind should error")
	}

	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/proj")
	// Duplicate name.
	if _, _, err := c.run("", "agent", "add", "1", "--kind", "claude", "--cwd", "/proj"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("duplicate agent name should error clearly, got: %v", err)
	}
	// Bind unknown agent.
	if _, _, err := c.run("", "bind", "ghost", "--session", "/tmp/x"); err == nil {
		t.Error("bind unknown agent should error")
	}
	// Inspect unknown run.
	if _, _, err := c.run("", "state", "ghost"); err == nil {
		t.Error("state of unknown run should error")
	}
}

func TestCLIRemainingStubsAreHonest(t *testing.T) {
	c := newCLI(t)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/proj")
	c.mustRun("", "agent", "add", "2", "--kind", "claude", "--cwd", "/proj")
	c.mustRun("", "bind", "1", "--session", "/tmp/codex.jsonl", "--tmux", "riff_debate1_1")

	_, _, err := c.run("", "extract", "1", "--timeout", "0")
	if err == nil || !strings.Contains(err.Error(), "--timeout") {
		t.Errorf("extract should validate --timeout, got: %v", err)
	}
	// extract: unbound agent → validation error before script dispatch.
	_, _, err = c.run("", "extract", "2")
	if err == nil || !strings.Contains(err.Error(), "no session_path") {
		t.Errorf("extract on unbound agent should report missing session_path, got: %v", err)
	}

	// send: tmux-bound agent needs an available tmux binary.
	t.Setenv("RIFF_TMUX_BIN", filepath.Join(t.TempDir(), "missing-tmux"))
	_, _, err = c.run("hello from stdin", "send", "1", "-")
	if err == nil || !strings.Contains(err.Error(), "tmux binary") {
		t.Errorf("send should report missing tmux clearly, got: %v", err)
	}
	// send: agent without tmux target → real validation error.
	_, _, err = c.run("", "send", "2", "--text", "hi")
	if err == nil || !strings.Contains(err.Error(), "no tmux_target") {
		t.Errorf("send on agent without tmux should report missing tmux_target, got: %v", err)
	}
	// send: no input source.
	if _, _, err := c.run("", "send", "1"); err == nil {
		t.Error("send with no input source should error")
	}

	// spawn is wired separately in spawn_test.go because it shells out.
}
