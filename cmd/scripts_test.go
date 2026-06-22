package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRiffScriptPathUsesOverrideFirst(t *testing.T) {
	overrideDir := t.TempDir()
	t.Setenv("RIFF_SCRIPTS_DIR", overrideDir)

	exeDir := t.TempDir()
	writeEmptyBundledScript(t, filepath.Join(exeDir, "scripts"), "extract-codex.sh")
	withScriptExecutablePath(t, filepath.Join(exeDir, "riff"))

	got, err := riffScriptPath("extract", "codex")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(overrideDir, "extract-codex.sh")
	if got != want {
		t.Fatalf("script path = %q, want override path %q", got, want)
	}
}

func TestRiffScriptPathUsesExecutableBundleBeforeSourceTree(t *testing.T) {
	t.Setenv("RIFF_SCRIPTS_DIR", "")

	exeDir := t.TempDir()
	exeScript := writeEmptyBundledScript(t, filepath.Join(exeDir, "scripts"), "extract-codex.sh")
	withScriptExecutablePath(t, filepath.Join(exeDir, "riff"))

	repoRoot := t.TempDir()
	sourcePath := filepath.Join(repoRoot, "cmd", "scripts.go")
	writeEmptyBundledScript(t, filepath.Join(repoRoot, "scripts"), "extract-codex.sh")
	withScriptSourceFilePath(t, sourcePath)

	got, err := riffScriptPath("extract", "codex")
	if err != nil {
		t.Fatal(err)
	}
	if got != exeScript {
		t.Fatalf("script path = %q, want executable-adjacent path %q", got, exeScript)
	}
}

func TestRiffScriptPathFallsBackFromExecutableToSourceTree(t *testing.T) {
	t.Setenv("RIFF_SCRIPTS_DIR", "")
	exeDir := t.TempDir()
	withScriptExecutablePath(t, filepath.Join(exeDir, "riff"))

	repoRoot := t.TempDir()
	sourcePath := filepath.Join(repoRoot, "cmd", "scripts.go")
	writeEmptyBundledScript(t, filepath.Join(repoRoot, "scripts"), "extract-codex.sh")
	withScriptSourceFilePath(t, sourcePath)

	got, err := riffScriptPath("extract", "codex")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(repoRoot, "scripts", "extract-codex.sh")
	if got != want {
		t.Fatalf("script path = %q, want source-tree path %q", got, want)
	}
}

func TestRiffScriptPathIgnoresRelativeSourceTreeFallback(t *testing.T) {
	t.Setenv("RIFF_SCRIPTS_DIR", "")

	exeDir := t.TempDir()
	withScriptExecutablePath(t, filepath.Join(exeDir, "riff"))
	workingDir := t.TempDir()
	writeEmptyBundledScript(t, filepath.Join(workingDir, "scripts"), "extract-codex.sh")
	withScriptSourceFilePath(t, filepath.Join("cmd", "scripts.go"))
	withWorkingDir(t, workingDir)

	_, err := riffScriptPath("extract", "codex")
	if err == nil {
		t.Fatal("script path lookup should fail when only a cwd-relative source fallback exists")
	}
	if !strings.Contains(err.Error(), "could not find bundled script") {
		t.Fatalf("script path error = %v, want missing bundled script error", err)
	}
}

func TestRiffScriptPathReturnsStatErrors(t *testing.T) {
	t.Setenv("RIFF_SCRIPTS_DIR", "")

	exeDir := t.TempDir()
	candidate := filepath.Join(exeDir, "scripts", "extract-codex.sh")
	withScriptExecutablePath(t, filepath.Join(exeDir, "riff"))
	withScriptSourceFilePath(t, filepath.Join("cmd", "scripts.go"))
	statErr := errors.New("permission denied")
	withScriptStat(t, func(path string) (os.FileInfo, error) {
		if path == candidate {
			return nil, statErr
		}
		return nil, os.ErrNotExist
	})

	_, err := riffScriptPath("extract", "codex")
	if err == nil {
		t.Fatal("script path lookup should fail on non-not-exist stat errors")
	}
	if !errors.Is(err, statErr) || !strings.Contains(err.Error(), candidate) {
		t.Fatalf("script path error = %v, want wrapped stat error with candidate path", err)
	}
}

func writeEmptyBundledScript(t *testing.T, dir string, name string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/usr/bin/env sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
