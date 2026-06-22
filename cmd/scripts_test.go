package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRiffScriptPathUsesOverrideFirst(t *testing.T) {
	overrideDir := t.TempDir()
	t.Setenv("RIFF_SCRIPTS_DIR", overrideDir)

	exeDir := t.TempDir()
	writeEmptyBundledScript(t, filepath.Join(exeDir, "scripts"), "extract-codex.sh")
	withScriptExecutablePath(t, filepath.Join(exeDir, "riff"))

	got, err := riffScriptPath("extract-codex.sh")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(overrideDir, "extract-codex.sh")
	if got != want {
		t.Fatalf("script path = %q, want override path %q", got, want)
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

	got, err := riffScriptPath("extract-codex.sh")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(repoRoot, "scripts", "extract-codex.sh")
	if got != want {
		t.Fatalf("script path = %q, want source-tree path %q", got, want)
	}
}

func writeEmptyBundledScript(t *testing.T, dir string, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/usr/bin/env sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}
