package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var (
	scriptExecutablePath = os.Executable
	scriptSourceFilePath = func() (string, bool) {
		_, file, _, ok := runtime.Caller(0)
		return file, ok
	}
	scriptStat = os.Stat
)

func riffScriptPath(script string) (string, error) {
	if dir := strings.TrimSpace(os.Getenv("RIFF_SCRIPTS_DIR")); dir != "" {
		return filepath.Join(dir, script), nil
	}

	// Packaged binaries look beside the executable. Source-built binaries can
	// still use the source tree, but never the caller's working directory.
	candidates, err := bundledScriptCandidates(script)
	for _, candidate := range candidates {
		if _, statErr := scriptStat(candidate); statErr == nil {
			return candidate, nil
		} else if !os.IsNotExist(statErr) {
			return "", fmt.Errorf("checking bundled script %s: %w", candidate, statErr)
		}
	}
	if len(candidates) > 0 {
		return candidates[0], nil
	}
	return "", fmt.Errorf("locating riff executable for bundled scripts: %w", err)
}

func bundledScriptCandidates(script string) ([]string, error) {
	var candidates []string
	exe, err := scriptExecutablePath()
	if err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "scripts", script))
	}
	if source, ok := scriptSourceFilePath(); ok && filepath.IsAbs(source) {
		repoRoot := filepath.Dir(filepath.Dir(source))
		candidates = append(candidates, filepath.Join(repoRoot, "scripts", script))
	}
	return candidates, err
}
