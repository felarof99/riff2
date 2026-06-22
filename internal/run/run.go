// Package run is the domain core of riff: the on-disk run registry and the pure
// helpers around it. A "run" is one named conversation (e.g. "debate1"); it owns
// a small set of agents, each pinned to a kind, a working dir, a launch command,
// and — once spawned or bound — a tmux target and a native session JSONL path.
//
// Everything kind-specific and fiddly (the tmux /status dance, JSONL extraction)
// lives in shell scripts, not here. This package only models state and the
// kind-agnostic rules around it, so it stays small and fully testable.
package run

import (
	"fmt"
	"strings"
)

// Kind enumerates the supported agent backends. riff validates against this set
// strictly; an unknown kind is always an error.
const (
	KindClaude   = "claude"
	KindCodex    = "codex"
	KindMediator = "mediator"
)

// Agent is one registered participant in a run. TmuxTarget and SessionPath are
// empty until `riff spawn` discovers them or `riff bind` sets them by hand.
type Agent struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Cwd         string `json:"cwd"`
	Cmd         string `json:"cmd"`
	TmuxTarget  string `json:"tmux_target"`
	SessionPath string `json:"session_path"`
}

// Run is the whole registry for one named run, serialized to agents.json.
type Run struct {
	Run    string  `json:"run"`
	Agents []Agent `json:"agents"`
}

// Find returns a pointer to the agent with the given name (and true), or nil and
// false. The pointer aliases the slice element, so callers can mutate in place
// and then Save.
func (r *Run) Find(name string) (*Agent, bool) {
	for i := range r.Agents {
		if r.Agents[i].Name == name {
			return &r.Agents[i], true
		}
	}
	return nil, false
}

// Add appends a new agent, returning an error if the name is already taken.
// Names are compared exactly (case-sensitive); "1" and "2" are valid names.
func (r *Run) Add(a Agent) error {
	if _, exists := r.Find(a.Name); exists {
		return fmt.Errorf("agent %q already exists in run %q", a.Name, r.Run)
	}
	r.Agents = append(r.Agents, a)
	return nil
}

// ValidateKind normalizes (trims + lowercases) and strictly validates a kind.
// It returns the canonical lowercase kind, or an error naming the allowed set.
func ValidateKind(kind string) (string, error) {
	switch k := strings.ToLower(strings.TrimSpace(kind)); k {
	case KindClaude, KindCodex, KindMediator:
		return k, nil
	default:
		return "", fmt.Errorf("invalid kind %q: must be %q, %q, or %q", kind, KindClaude, KindCodex, KindMediator)
	}
}

// ValidateRunName rejects names that are empty or unsafe as a directory segment
// (run names become the run directory under .riff/runs/). Ordinary names like
// "debate1" or "1" pass.
func ValidateRunName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return fmt.Errorf("run name must not be empty")
	case name == "." || name == "..":
		return fmt.Errorf("invalid run name %q", name)
	case strings.ContainsAny(name, "/\\"):
		return fmt.Errorf("run name %q must not contain a path separator", name)
	case strings.ContainsAny(name, " \t\n"):
		return fmt.Errorf("run name %q must not contain whitespace", name)
	}
	return nil
}

// ValidateAgentName rejects empty or whitespace-bearing agent names. Agent names
// are otherwise free strings — numeric names like "1" are intentionally allowed.
func ValidateAgentName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return fmt.Errorf("agent name must not be empty")
	case strings.ContainsAny(name, " \t\n"):
		return fmt.Errorf("agent name %q must not contain whitespace", name)
	}
	return nil
}

// TmuxTarget is the default tmux session name riff uses for an agent:
// riff_<run>_<name>. `riff bind --tmux` can override it; `riff spawn` computes it.
func TmuxTarget(runName, agentName string) string {
	return fmt.Sprintf("riff_%s_%s", runName, agentName)
}

// ScriptName returns the kind-specific shell script that owns an action
// ("spawn" or "extract"), e.g. ScriptName("spawn", "claude") == "spawn-claude.sh".
// Used in messages today; the spawn/extract wrappers will invoke it later.
func ScriptName(action, kind string) string {
	return fmt.Sprintf("%s-%s.sh", action, kind)
}
