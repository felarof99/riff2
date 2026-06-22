package cmd

import (
	"bytes"
	"fmt"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/felarof01/riff2/internal/run"
	"github.com/spf13/cobra"
)

var (
	extractPollInterval = time.Second
	extractQuietPeriod  = 2 * time.Second
)

func newExtractCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "extract NAME [--last-n N] [--wait]",
		Short: "Print an agent's last answer from its session JSONL",
		Long: "Extract the last message (or last N) from the agent's native session JSONL.\n" +
			"Dispatches by kind to scripts/extract-<kind>.sh with the stored path.\n" +
			"--wait blocks until the session file grows then goes quiet before extracting.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			lastN, _ := cmd.Flags().GetInt("last-n")
			wait, _ := cmd.Flags().GetBool("wait")
			timeout, _ := cmd.Flags().GetInt("timeout")
			if lastN < 1 {
				return fmt.Errorf("--last-n must be >= 1")
			}
			if timeout < 1 {
				return fmt.Errorf("--timeout must be >= 1")
			}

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
				return fmt.Errorf("mediator targets do not have native answer JSONL; use `riff send %s --text ...` for notifications", name)
			}
			// Extraction needs a bound session file.
			if ag.SessionPath == "" {
				return fmt.Errorf("agent %q has no session_path yet; run `riff bind %s --session PATH` (or `riff spawn %s`) first", name, name, name)
			}
			kind, err := run.ValidateKind(ag.Kind)
			if err != nil {
				return err
			}
			if wait {
				if err := waitForExtractSession(ag.SessionPath, timeout); err != nil {
					return err
				}
			}

			script := run.ScriptName("extract", kind)
			scriptPath := filepath.Join(extractScriptsDir(), script)
			var stderr bytes.Buffer
			extract := osexec.Command(scriptPath, ag.SessionPath, strconv.Itoa(lastN))
			extract.Stdout = cmd.OutOrStdout()
			extract.Stderr = &stderr
			if err := extract.Run(); err != nil {
				msg := strings.TrimSpace(stderr.String())
				if msg == "" {
					return fmt.Errorf("%s failed: %w", script, err)
				}
				return fmt.Errorf("%s failed: %w: %s", script, err, msg)
			}
			return nil
		},
	}
	cmd.Flags().Int("last-n", 1, "number of trailing messages to print")
	cmd.Flags().Bool("wait", false, "wait until the agent finishes writing, then extract")
	cmd.Flags().Int("timeout", 120, "seconds to wait for output under --wait")
	return cmd
}

func extractScriptsDir() string {
	if d := strings.TrimSpace(os.Getenv("RIFF_SCRIPTS_DIR")); d != "" {
		return d
	}
	return "scripts"
}

func waitForExtractSession(path string, timeoutSeconds int) error {
	deadline := time.Now().Add(time.Duration(timeoutSeconds) * time.Second)
	recordedSize, lastSize, err := initialExtractSessionSize(path)
	if err != nil {
		return err
	}
	grown := false
	var quietSince time.Time

	for {
		info, statErr := os.Stat(path)
		now := time.Now()
		if statErr != nil {
			if !os.IsNotExist(statErr) {
				return fmt.Errorf("checking session file %s: %w", path, statErr)
			}
		} else {
			size := info.Size()
			if size > recordedSize {
				grown = true
			}
			if grown {
				if size != lastSize {
					lastSize = size
					quietSince = now
				} else if quietSince.IsZero() {
					quietSince = now
				} else if now.Sub(quietSince) >= extractQuietPeriod {
					return nil
				}
			}
		}

		if !time.Now().Before(deadline) {
			return fmt.Errorf("timed out after %ds waiting for session file %s to appear, grow, and go quiet", timeoutSeconds, path)
		}
		sleep := extractPollInterval
		if remaining := time.Until(deadline); remaining < sleep {
			sleep = remaining
		}
		if sleep > 0 {
			time.Sleep(sleep)
		}
	}
}

func initialExtractSessionSize(path string) (recordedSize int64, lastSize int64, err error) {
	info, err := os.Stat(path)
	if err == nil {
		return info.Size(), info.Size(), nil
	}
	if os.IsNotExist(err) {
		return 0, 0, nil
	}
	return 0, 0, fmt.Errorf("checking session file %s: %w", path, err)
}
