package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpawnDispatchesOverrideScriptAndStoresMetadata(t *testing.T) {
	c := newCLI(t)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/work/project", "--cmd", "codex --profile smoke")

	scriptsDir := t.TempDir()
	argsPath := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("RIFF_SCRIPTS_DIR", scriptsDir)
	t.Setenv("RIFF_FAKE_ARGS", argsPath)
	writeFakeSpawnScript(t, scriptsDir, "spawn-codex.sh", `#!/usr/bin/env bash
set -euo pipefail
printf '%s\n%s\n%s\n' "$1" "$2" "$3" > "$RIFF_FAKE_ARGS"
echo "warning: future rollout path" >&2
printf '{"kind":"codex","tmux_target":"%s","session_path":"/tmp/rollout.jsonl"}\n' "$1"
`)

	out, errBuf, err := c.run("", "spawn", "1")
	if err != nil {
		t.Fatalf("spawn: %v\nstderr: %s", err, errBuf)
	}
	if !strings.Contains(out, `spawned agent "1"`) || !strings.Contains(out, `session_path="/tmp/rollout.jsonl"`) {
		t.Errorf("spawn stdout: %q", out)
	}
	if !strings.Contains(errBuf, "future rollout path") {
		t.Errorf("script warning should pass through stderr, got: %q", errBuf)
	}

	argsRaw, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatal(err)
	}
	gotArgs := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	wantArgs := []string{"riff_debate1_1", "/work/project", "codex --profile smoke"}
	if len(gotArgs) != len(wantArgs) {
		t.Fatalf("script args = %#v, want %#v", gotArgs, wantArgs)
	}
	for i := range wantArgs {
		if gotArgs[i] != wantArgs[i] {
			t.Errorf("arg %d = %q, want %q", i+1, gotArgs[i], wantArgs[i])
		}
	}

	agent := readAgentFromRegistry(t, c.riffDir(), "debate1", "1")
	if agent.TmuxTarget != "riff_debate1_1" || agent.SessionPath != "/tmp/rollout.jsonl" {
		t.Errorf("stored metadata wrong: %+v", agent)
	}
}

func TestSpawnFallbackFindsBundledScriptOutsideCwd(t *testing.T) {
	c := newCLI(t)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/work/project", "--cmd", "codex --profile smoke")

	t.Setenv("RIFF_SCRIPTS_DIR", "")
	bundleDir := t.TempDir()
	scriptDir := filepath.Join(bundleDir, "scripts")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFakeSpawnScript(t, scriptDir, "spawn-codex.sh", `#!/usr/bin/env bash
set -euo pipefail
printf '{"kind":"codex","tmux_target":"%s","session_path":"/tmp/bundled-rollout.jsonl"}\n' "$1"
`)
	withScriptExecutablePath(t, filepath.Join(bundleDir, "riff"))
	withWorkingDir(t, t.TempDir())

	out, errBuf, err := c.run("", "spawn", "1")
	if err != nil {
		t.Fatalf("spawn: %v\nstderr: %s", err, errBuf)
	}
	if !strings.Contains(out, `spawned agent "1"`) || !strings.Contains(out, `session_path="/tmp/bundled-rollout.jsonl"`) {
		t.Errorf("spawn stdout: %q", out)
	}
}

func TestSpawnKindMismatchErrors(t *testing.T) {
	c := newCLI(t)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/work")

	scriptsDir := t.TempDir()
	t.Setenv("RIFF_SCRIPTS_DIR", scriptsDir)
	writeFakeSpawnScript(t, scriptsDir, "spawn-codex.sh", `#!/usr/bin/env bash
set -euo pipefail
printf '{"kind":"claude","tmux_target":"%s","session_path":"/tmp/claude.jsonl"}\n' "$1"
`)

	_, _, err := c.run("", "spawn", "1")
	if err == nil || !strings.Contains(err.Error(), "kind mismatch") {
		t.Fatalf("spawn mismatch error = %v, want kind mismatch", err)
	}
	agent := readAgentFromRegistry(t, c.riffDir(), "debate1", "1")
	if agent.TmuxTarget != "" || agent.SessionPath != "" {
		t.Errorf("failed spawn should not store metadata: %+v", agent)
	}
}

func TestSpawnMalformedJSONErrors(t *testing.T) {
	c := newCLI(t)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "claude", "--cwd", "/work")

	scriptsDir := t.TempDir()
	t.Setenv("RIFF_SCRIPTS_DIR", scriptsDir)
	writeFakeSpawnScript(t, scriptsDir, "spawn-claude.sh", `#!/usr/bin/env bash
set -euo pipefail
printf '{not-json'
`)

	_, _, err := c.run("", "spawn", "1")
	if err == nil || !strings.Contains(err.Error(), "spawn metadata JSON") {
		t.Fatalf("spawn malformed JSON error = %v, want JSON parse error", err)
	}
}

func TestSpawnScriptExitSurfacesStderr(t *testing.T) {
	c := newCLI(t)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "1", "--kind", "codex", "--cwd", "/work")

	scriptsDir := t.TempDir()
	t.Setenv("RIFF_SCRIPTS_DIR", scriptsDir)
	writeFakeSpawnScript(t, scriptsDir, "spawn-codex.sh", `#!/usr/bin/env bash
set -euo pipefail
echo "launch failed: no plausible rollout path" >&2
exit 7
`)

	_, _, err := c.run("", "spawn", "1")
	if err == nil {
		t.Fatal("spawn should fail when script exits non-zero")
	}
	if !strings.Contains(err.Error(), "launch failed: no plausible rollout path") {
		t.Fatalf("spawn error should include script stderr, got: %v", err)
	}
}

func TestSpawnMediatorErrorsClearly(t *testing.T) {
	c := newCLI(t)
	c.mustRun("", "init", "debate1")
	c.mustRun("", "agent", "add", "mediator", "--kind", "mediator", "--cwd", "/work")

	_, _, err := c.run("", "spawn", "mediator")
	if err == nil {
		t.Fatal("spawn mediator should fail")
	}
	if !strings.Contains(err.Error(), "mediator targets are bound manually") || !strings.Contains(err.Error(), "riff bind mediator --tmux TARGET") {
		t.Fatalf("spawn mediator error = %v, want manual bind guidance", err)
	}
}

func writeFakeSpawnScript(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func readAgentFromRegistry(t *testing.T, riffDir, runName, agentName string) struct {
	Name        string `json:"name"`
	TmuxTarget  string `json:"tmux_target"`
	SessionPath string `json:"session_path"`
} {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(riffDir, "runs", runName, "agents.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Agents []struct {
			Name        string `json:"name"`
			TmuxTarget  string `json:"tmux_target"`
			SessionPath string `json:"session_path"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	for _, agent := range r.Agents {
		if agent.Name == agentName {
			return agent
		}
	}
	t.Fatalf("agent %q not found in registry: %s", agentName, raw)
	return struct {
		Name        string `json:"name"`
		TmuxTarget  string `json:"tmux_target"`
		SessionPath string `json:"session_path"`
	}{}
}
