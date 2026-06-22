package run

import "testing"

func TestValidateKind(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"claude", "claude", false},
		{"codex", "codex", false},
		{"mediator", "mediator", false},
		{"Claude", "claude", false},  // case-insensitive, canonicalized
		{"  codex ", "codex", false}, // trimmed
		{"gpt", "", true},
		{"", "", true},
	}
	for _, c := range cases {
		got, err := ValidateKind(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("ValidateKind(%q): expected error", c.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("ValidateKind(%q): unexpected error %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ValidateKind(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestValidateRunName(t *testing.T) {
	ok := []string{"debate1", "1", "my-run", "run_2"}
	for _, n := range ok {
		if err := ValidateRunName(n); err != nil {
			t.Errorf("ValidateRunName(%q) unexpected error: %v", n, err)
		}
	}
	bad := []string{"", "   ", ".", "..", "a/b", "a\\b", "has space"}
	for _, n := range bad {
		if err := ValidateRunName(n); err == nil {
			t.Errorf("ValidateRunName(%q): expected error", n)
		}
	}
}

func TestValidateAgentName(t *testing.T) {
	// Numeric names must work — they are the canonical example in the design.
	for _, n := range []string{"1", "2", "alice", "agent-b"} {
		if err := ValidateAgentName(n); err != nil {
			t.Errorf("ValidateAgentName(%q) unexpected error: %v", n, err)
		}
	}
	for _, n := range []string{"", "  ", "two words"} {
		if err := ValidateAgentName(n); err == nil {
			t.Errorf("ValidateAgentName(%q): expected error", n)
		}
	}
}

func TestRunAddAndFind(t *testing.T) {
	r := &Run{Run: "debate1"}
	if err := r.Add(Agent{Name: "1", Kind: KindCodex}); err != nil {
		t.Fatalf("Add 1: %v", err)
	}
	if err := r.Add(Agent{Name: "2", Kind: KindClaude}); err != nil {
		t.Fatalf("Add 2: %v", err)
	}
	if err := r.Add(Agent{Name: "1", Kind: KindClaude}); err == nil {
		t.Error("Add duplicate name: expected error")
	}
	if len(r.Agents) != 2 {
		t.Fatalf("len(agents) = %d, want 2", len(r.Agents))
	}

	ag, ok := r.Find("2")
	if !ok {
		t.Fatal("Find(\"2\"): not found")
	}
	if ag.Kind != KindClaude {
		t.Errorf("agent 2 kind = %q, want claude", ag.Kind)
	}
	// The returned pointer aliases the slice element: mutation must stick.
	ag.SessionPath = "/tmp/s.jsonl"
	if r.Agents[1].SessionPath != "/tmp/s.jsonl" {
		t.Error("Find should return a mutable pointer into the slice")
	}
	if _, ok := r.Find("nope"); ok {
		t.Error("Find(\"nope\"): expected not found")
	}
}

func TestTmuxTargetAndScriptName(t *testing.T) {
	if got := TmuxTarget("debate1", "1"); got != "riff_debate1_1" {
		t.Errorf("TmuxTarget = %q, want riff_debate1_1", got)
	}
	if got := ScriptName("spawn", "claude"); got != "spawn-claude.sh" {
		t.Errorf("ScriptName = %q, want spawn-claude.sh", got)
	}
	if got := ScriptName("extract", "codex"); got != "extract-codex.sh" {
		t.Errorf("ScriptName = %q, want extract-codex.sh", got)
	}
}
