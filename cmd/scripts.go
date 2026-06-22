package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/felarof01/riff2/internal/run"
)

var (
	scriptExecutablePath = os.Executable
	scriptSourceFilePath = func() (string, bool) {
		_, file, _, ok := runtime.Caller(0)
		return file, ok
	}
	scriptStat         = os.Stat
	scriptEvalSymlinks = filepath.EvalSymlinks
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

	// Packaged binaries look beside the executable. Source-built binaries can
	// still use the source tree, but never the caller's working directory.
	candidates := defaultScriptPaths(name)
	for _, candidate := range candidates {
		info, statErr := scriptStat(candidate)
		if statErr == nil {
			if info == nil || !info.IsDir() {
				return candidate, nil
			}
			continue
		}
		if !os.IsNotExist(statErr) {
			return "", fmt.Errorf("checking bundled script %s: %w", candidate, statErr)
		}
	}

	return "", fmt.Errorf("could not find bundled script %q; set RIFF_SCRIPTS_DIR to override", name)
}

func defaultScriptPaths(script string) []string {
	var paths []string
	if exe, err := scriptExecutablePath(); err == nil {
		appendScriptPath(&paths, filepath.Join(filepath.Dir(exe), "scripts", script))
		if resolved, err := scriptEvalSymlinks(exe); err == nil {
			appendScriptPath(&paths, filepath.Join(filepath.Dir(resolved), "scripts", script))
		}
	}
	if source, ok := scriptSourceFilePath(); ok && filepath.IsAbs(source) {
		appendScriptPath(&paths, filepath.Join(filepath.Dir(source), "..", "scripts", script))
	}
	return paths
}

func appendScriptPath(paths *[]string, path string) {
	clean := filepath.Clean(path)
	for _, existing := range *paths {
		if existing == clean {
			return
		}
	}
	*paths = append(*paths, clean)
}
