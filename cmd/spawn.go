package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

func newSpawnCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "spawn NAME",
		Short: "Launch an agent in tmux and discover its native session",
		Long: "Run scripts/spawn-<kind>.sh to start the agent in tmux, do the\n" +
			"/status dance, discover the native session JSONL, and store tmux_target +\n" +
			"session_path. Blocks while the agent boots. RIFF_SCRIPTS_DIR overrides scripts/.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			st := openStore()
			r, err := activeRun(st)
			if err != nil {
				return err
			}
			ag, ok := r.Find(name)
			if !ok {
				return fmt.Errorf("no agent %q in run %q", name, r.Run)
			}
			if ag.Kind == run.KindMediator {
				return fmt.Errorf("mediator targets are bound manually and cannot be spawned; run `riff bind %s --tmux TARGET`", name)
			}
			target := run.TmuxTarget(r.Run, ag.Name)
			meta, stderr, err := runSpawnScript(ag, target)
			if err != nil {
				return err
			}
			if stderr != "" {
				fmt.Fprint(cmd.ErrOrStderr(), stderr)
			}
			ag.TmuxTarget = meta.TmuxTarget
			ag.SessionPath = meta.SessionPath
			if err := st.Save(r); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "spawned agent %q: kind=%s tmux_target=%q session_path=%q\n",
				ag.Name, ag.Kind, ag.TmuxTarget, ag.SessionPath)
			return nil
		},
	}
	return cmd
}

type spawnMetadata struct {
	Kind        string `json:"kind"`
	TmuxTarget  string `json:"tmux_target"`
	SessionPath string `json:"session_path"`
}

func runSpawnScript(ag *run.Agent, target string) (spawnMetadata, string, error) {
	var meta spawnMetadata
	script, err := spawnScriptPath(ag.Kind)
	if err != nil {
		return meta, "", err
	}

	var stdout, stderr bytes.Buffer
	spawn := exec.Command(script, target, ag.Cwd, ag.Cmd)
	spawn.Stdout = &stdout
	spawn.Stderr = &stderr
	if err := spawn.Run(); err != nil {
		return meta, stderr.String(), fmt.Errorf("%s failed: %w%s", script, err, stderrSuffix(stderr.String()))
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &meta); err != nil {
		return meta, stderr.String(), fmt.Errorf("parsing %s output as spawn metadata JSON: %w", script, err)
	}
	if meta.Kind != ag.Kind {
		return meta, stderr.String(), fmt.Errorf("spawn script kind mismatch: agent %q is %q but script returned %q", ag.Name, ag.Kind, meta.Kind)
	}
	if strings.TrimSpace(meta.TmuxTarget) == "" {
		return meta, stderr.String(), fmt.Errorf("spawn script returned empty tmux_target")
	}
	if strings.TrimSpace(meta.SessionPath) == "" {
		return meta, stderr.String(), fmt.Errorf("spawn script returned empty session_path")
	}
	return meta, stderr.String(), nil
}

func spawnScriptPath(kind string) (string, error) {
	switch kind {
	case run.KindClaude, run.KindCodex:
	default:
		return "", fmt.Errorf("unsupported agent kind %q", kind)
	}
	dir := strings.TrimSpace(os.Getenv("RIFF_SCRIPTS_DIR"))
	if dir == "" {
		dir = "scripts"
	}
	return filepath.Join(dir, run.ScriptName("spawn", kind)), nil
}

func stderrSuffix(stderr string) string {
	if strings.TrimSpace(stderr) == "" {
		return ""
	}
	return ": " + strings.TrimSpace(stderr)
}
