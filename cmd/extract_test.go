package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

func TestExtractFindsBundledScriptOutsideCallerCwd(t *testing.T) {
	repoRoot := testRepoRoot(t)
	bundleDir := t.TempDir()
	binPath := filepath.Join(bundleDir, "riff")
	build := exec.Command("go", "build", "-trimpath", "-o", binPath, ".")
	build.Dir = repoRoot
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	copyTestScripts(t, filepath.Join(repoRoot, "scripts"), filepath.Join(bundleDir, "scripts"))

	stateDir := filepath.Join(t.TempDir(), "state")
	session := writeExtractSession(t, "codex.jsonl", `{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hello from bundled script"}]}}`+"\n")
	outsideCwd := t.TempDir()
	env := append(envWithout("RIFF_SCRIPTS_DIR", "RIFF_HOME", "RIFF_DIR"), "RIFF_HOME="+stateDir, "RIFF_DIR=")

	runBuiltRiff(t, binPath, outsideCwd, env, "init", "debate1")
	runBuiltRiff(t, binPath, outsideCwd, env, "agent", "add", "1", "--kind", "codex", "--cwd", "/tmp")
	runBuiltRiff(t, binPath, outsideCwd, env, "bind", "1", "--session", session)

	out := runBuiltRiff(t, binPath, outsideCwd, env, "extract", "1")
	if out != "hello from bundled script\n" {
		t.Fatalf("extract stdout = %q, want bundled script output", out)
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

func testRepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), ".."))
}

func copyTestScripts(t *testing.T, srcDir, dstDir string) {
	t.Helper()
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		src := filepath.Join(srcDir, entry.Name())
		dst := filepath.Join(dstDir, entry.Name())
		raw, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, raw, info.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
}

func envWithout(keys ...string) []string {
	drop := make(map[string]bool, len(keys))
	for _, key := range keys {
		drop[key] = true
	}
	var env []string
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if !drop[key] {
			env = append(env, kv)
		}
	}
	return env
}

func runBuiltRiff(t *testing.T, binPath, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("riff %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}
