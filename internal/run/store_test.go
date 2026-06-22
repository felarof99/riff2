package run

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newStore returns a Store rooted at a fresh temp dir.
func newStore(t *testing.T) *Store {
	t.Helper()
	return &Store{Dir: t.TempDir()}
}

func TestInitCreatesAndActivates(t *testing.T) {
	st := newStore(t)
	r, created, err := st.Init("debate1")
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if !created {
		t.Error("first Init should report created=true")
	}
	if r.Run != "debate1" {
		t.Errorf("run = %q, want debate1", r.Run)
	}
	if _, err := os.Stat(st.AgentsPath("debate1")); err != nil {
		t.Errorf("agents.json not written: %v", err)
	}
	cur, err := st.Current()
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if cur != "debate1" {
		t.Errorf("current = %q, want debate1", cur)
	}
}

func TestInitIsIdempotentAndPreservesAgents(t *testing.T) {
	st := newStore(t)
	r, _, err := st.Init("debate1")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Add(Agent{Name: "1", Kind: KindCodex}); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(r); err != nil {
		t.Fatal(err)
	}

	// Re-init must not clobber the existing agent and must report created=false.
	r2, created, err := st.Init("debate1")
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Error("re-Init should report created=false")
	}
	if len(r2.Agents) != 1 || r2.Agents[0].Name != "1" {
		t.Errorf("re-Init lost agents: %+v", r2.Agents)
	}
}

func TestInitRejectsBadName(t *testing.T) {
	st := newStore(t)
	if _, _, err := st.Init("a/b"); err == nil {
		t.Error("Init with path separator should error")
	}
}

func TestLoadUsesCurrentWhenEmpty(t *testing.T) {
	st := newStore(t)
	if _, _, err := st.Init("debate1"); err != nil {
		t.Fatal(err)
	}
	r, err := st.Load("")
	if err != nil {
		t.Fatalf("Load(\"\"): %v", err)
	}
	if r.Run != "debate1" {
		t.Errorf("active run = %q, want debate1", r.Run)
	}
}

func TestLoadMissingRunErrors(t *testing.T) {
	st := newStore(t)
	if _, err := st.Load("ghost"); err == nil {
		t.Error("Load of missing run should error")
	}
}

func TestCurrentMissingErrors(t *testing.T) {
	st := newStore(t)
	if _, err := st.Current(); err == nil {
		t.Error("Current with no active run should error")
	}
	if _, err := st.Load(""); err == nil {
		t.Error("Load(\"\") with no active run should error")
	}
}

func TestDefaultDirHonorsRiffHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("RIFF_HOME", home)
	t.Setenv("RIFF_DIR", "")
	if got := DefaultDir(); got != home {
		t.Errorf("DefaultDir() = %q, want RIFF_HOME %q", got, home)
	}
}

func TestDefaultDirKeepsLegacyRiffDirAlias(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("RIFF_HOME", "")
	t.Setenv("RIFF_DIR", dir)
	if got := DefaultDir(); got != dir {
		t.Errorf("DefaultDir() = %q, want RIFF_DIR %q", got, dir)
	}
}

func TestSaveRoundTripJSONShape(t *testing.T) {
	st := newStore(t)
	r := &Run{Run: "debate1", Agents: []Agent{
		{Name: "1", Kind: KindCodex, Cwd: "/proj", Cmd: "codex", TmuxTarget: "riff_debate1_1", SessionPath: "/s.jsonl"},
	}}
	if err := st.Save(r); err != nil {
		t.Fatal(err)
	}

	// Round-trip through Load.
	got, err := st.Load("debate1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Agents[0] != r.Agents[0] {
		t.Errorf("round-trip mismatch:\n got %+v\nwant %+v", got.Agents[0], r.Agents[0])
	}

	// Verify the on-disk JSON uses the documented keys.
	raw, err := os.ReadFile(st.AgentsPath("debate1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"run"`, `"agents"`, `"name"`, `"kind"`, `"cwd"`, `"cmd"`, `"tmux_target"`, `"session_path"`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("agents.json missing key %s:\n%s", key, raw)
		}
	}
}

func TestEmptyAgentsSerializeAsArray(t *testing.T) {
	st := newStore(t)
	if _, _, err := st.Init("debate1"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(st.AgentsPath("debate1"))
	if err != nil {
		t.Fatal(err)
	}
	// Must be [] not null so consumers can iterate unconditionally.
	var doc struct {
		Agents json.RawMessage `json:"agents"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(doc.Agents)) != "[]" {
		t.Errorf("empty agents = %s, want []", doc.Agents)
	}
}

func TestLogRoundTrip(t *testing.T) {
	st := newStore(t)
	if _, _, err := st.Init("debate1"); err != nil {
		t.Fatal(err)
	}
	// Missing log → empty, no error.
	entries, err := st.ReadLog("debate1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("fresh log should be empty, got %d", len(entries))
	}

	if err := st.AppendLog("debate1", LogEntry{From: "1", To: "2", Bytes: 12, Preview: "hello"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AppendLog("debate1", LogEntry{Time: "2026-06-21T00:00:00Z", To: "1", Bytes: 5}); err != nil {
		t.Fatal(err)
	}
	entries, err = st.ReadLog("debate1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(entries))
	}
	if entries[0].From != "1" || entries[0].To != "2" || entries[0].Bytes != 12 {
		t.Errorf("entry 0 wrong: %+v", entries[0])
	}
	if entries[0].Time == "" {
		t.Error("AppendLog should stamp a time when none is given")
	}
	if entries[1].Time != "2026-06-21T00:00:00Z" {
		t.Errorf("explicit time not preserved: %q", entries[1].Time)
	}
}

func TestReadLogToleratesGarbageLine(t *testing.T) {
	st := newStore(t)
	if _, _, err := st.Init("debate1"); err != nil {
		t.Fatal(err)
	}
	// A valid line, a half-written/garbage line, and a blank line.
	content := `{"time":"t","to":"2","bytes":1}` + "\n" + `{"to":"3"` + "\n\n"
	if err := os.WriteFile(st.LogPath("debate1"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := st.ReadLog("debate1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("garbage line should be skipped, got %d entries", len(entries))
	}
}

func TestTranscriptRoundTrip(t *testing.T) {
	st := newStore(t)
	if _, _, err := st.Init("debate1"); err != nil {
		t.Fatal(err)
	}
	// Missing transcript -> empty, no error.
	entries, err := st.ReadTranscript("debate1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("fresh transcript should be empty, got %d", len(entries))
	}

	if err := st.AppendTranscript("debate1", TranscriptEntry{Agent: "1", Kind: KindCodex, Source: "append", Bytes: 12, Preview: "hello", Text: "hello\nthere"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AppendTranscript("debate1", TranscriptEntry{Time: "2026-06-21T00:00:00Z", Agent: "2", Kind: KindClaude, Source: "append", Bytes: 5, Text: "world"}); err != nil {
		t.Fatal(err)
	}
	entries, err = st.ReadTranscript("debate1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(entries))
	}
	if entries[0].Agent != "1" || entries[0].Kind != KindCodex || entries[0].Source != "append" || entries[0].Bytes != 12 || entries[0].Preview != "hello" || entries[0].Text != "hello\nthere" {
		t.Errorf("entry 0 wrong: %+v", entries[0])
	}
	if entries[0].Time == "" {
		t.Error("AppendTranscript should stamp a time when none is given")
	}
	if entries[1].Time != "2026-06-21T00:00:00Z" {
		t.Errorf("explicit time not preserved: %q", entries[1].Time)
	}
}

func TestReadTranscriptToleratesGarbageLine(t *testing.T) {
	st := newStore(t)
	if _, _, err := st.Init("debate1"); err != nil {
		t.Fatal(err)
	}
	content := `{"time":"t","agent":"1","kind":"codex","source":"append","bytes":1,"text":"x"}` + "\n\n" + `{"agent":"2"`
	if err := os.WriteFile(st.TranscriptPath("debate1"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := st.ReadTranscript("debate1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("garbage line should be skipped, got %d entries", len(entries))
	}
}

func TestReadTranscriptErrorsOnMalformedMiddleLine(t *testing.T) {
	st := newStore(t)
	if _, _, err := st.Init("debate1"); err != nil {
		t.Fatal(err)
	}
	content := `{"time":"t","agent":"1","kind":"codex","source":"append","bytes":1,"text":"x"}` + "\n" + `{"agent":"bad"` + "\n" + `{"time":"t","agent":"2","kind":"claude","source":"append","bytes":1,"text":"y"}` + "\n"
	if err := os.WriteFile(st.TranscriptPath("debate1"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ReadTranscript("debate1"); err == nil || !strings.Contains(err.Error(), "parsing transcript") {
		t.Fatalf("ReadTranscript error = %v, want parsing transcript error", err)
	}
}

func TestTranscriptRoundTripsLargeEntry(t *testing.T) {
	st := newStore(t)
	if _, _, err := st.Init("debate1"); err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("x", 2*1024*1024)
	if err := st.AppendTranscript("debate1", TranscriptEntry{Agent: "1", Kind: KindCodex, Source: "append", Bytes: len(text), Text: text}); err != nil {
		t.Fatal(err)
	}
	entries, err := st.ReadTranscript("debate1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Text != text {
		t.Fatalf("large transcript did not round-trip: entries=%d", len(entries))
	}
}

func TestWriteFileAtomicOverwrites(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	if err := writeFileAtomic(p, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(p, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "two" {
		t.Errorf("content = %q, want two", got)
	}
	// No stray temp files left behind.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("expected 1 file, found %d", len(entries))
	}
}
