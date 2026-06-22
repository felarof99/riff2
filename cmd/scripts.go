package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/felarof01/riff2/internal/run"
)

func riffScriptPath(action, kind string) (string, error) {
	switch action {
	case "extract", "spawn":
	default:
		return "", fmt.Errorf("unsupported script action %q", action)
	}
	kind, err := run.ValidateKind(kind)
	if err != nil {
		return "", err
	}

	name := run.ScriptName(action, kind)
	if dir := strings.TrimSpace(os.Getenv("RIFF_SCRIPTS_DIR")); dir != "" {
		return filepath.Join(dir, name), nil
	}

	for _, dir := range defaultScriptDirs() {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}

	return "", fmt.Errorf("could not find bundled script %q; set RIFF_SCRIPTS_DIR to override", name)
}

func defaultScriptDirs() []string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		appendScriptDir(&dirs, filepath.Join(filepath.Dir(exe), "scripts"))
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			appendScriptDir(&dirs, filepath.Join(filepath.Dir(resolved), "scripts"))
		}
	}
	if _, file, _, ok := runtime.Caller(0); ok && filepath.IsAbs(file) {
		appendScriptDir(&dirs, filepath.Join(filepath.Dir(file), "..", "scripts"))
	}
	appendScriptDir(&dirs, "scripts")
	return dirs
}

func appendScriptDir(dirs *[]string, dir string) {
	clean := filepath.Clean(dir)
	for _, existing := range *dirs {
		if existing == clean {
			return
		}
	}
	*dirs = append(*dirs, clean)
}
