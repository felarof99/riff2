package run

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Store is the .riff workspace on disk. It is rooted at a single directory so
// tests can point it at a temp dir and the binary can point it at <cwd>/.riff.
//
// Layout:
//
//	<Dir>/current              one line: the active run name
//	<Dir>/runs/<name>/agents.json   the registry for that run
//	<Dir>/runs/<name>/log.jsonl     optional: one JSON line per send
//	<Dir>/runs/<name>/transcript.jsonl optional: one JSON line per appended answer
type Store struct {
	Dir string
}

// DefaultDir resolves the riff state directory: RIFF_HOME if set, then the
// legacy RIFF_DIR alias, otherwise <cwd>/.riff. Env overrides point directly at
// the state root, so RIFF_HOME=/tmp/riff writes /tmp/riff/current.
func DefaultDir() string {
	if d := strings.TrimSpace(os.Getenv("RIFF_HOME")); d != "" {
		return d
	}
	if d := strings.TrimSpace(os.Getenv("RIFF_DIR")); d != "" {
		return d
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ".riff"
	}
	return filepath.Join(cwd, ".riff")
}

// Open returns a Store rooted at DefaultDir(). It does not touch the filesystem;
// directories are created lazily by Init/Save/SetCurrent.
func Open() *Store {
	return &Store{Dir: DefaultDir()}
}

func (s *Store) currentPath() string       { return filepath.Join(s.Dir, "current") }
func (s *Store) runsDir() string           { return filepath.Join(s.Dir, "runs") }
func (s *Store) runDir(name string) string { return filepath.Join(s.runsDir(), name) }
func (s *Store) AgentsPath(name string) string {
	return filepath.Join(s.runDir(name), "agents.json")
}
func (s *Store) LogPath(name string) string { return filepath.Join(s.runDir(name), "log.jsonl") }
func (s *Store) TranscriptPath(name string) string {
	return filepath.Join(s.runDir(name), "transcript.jsonl")
}

// Init creates the run directory and marks the run active. If agents.json
// already exists it is left untouched (Init is safe to re-run); otherwise an
// empty registry is written. The active run is always (re)pointed at name.
// Returns the run and whether a fresh registry was created.
func (s *Store) Init(name string) (*Run, bool, error) {
	if err := ValidateRunName(name); err != nil {
		return nil, false, err
	}
	if err := os.MkdirAll(s.runDir(name), 0o755); err != nil {
		return nil, false, fmt.Errorf("creating run dir: %w", err)
	}
	created := false
	r, err := s.read(name)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, false, err
		}
		r = &Run{Run: name, Agents: []Agent{}}
		if err := s.Save(r); err != nil {
			return nil, false, err
		}
		created = true
	}
	if err := s.SetCurrent(name); err != nil {
		return nil, false, err
	}
	return r, created, nil
}

// Load reads the registry for name, or for the active run when name is empty.
func (s *Store) Load(name string) (*Run, error) {
	resolved, err := s.ResolveName(name)
	if err != nil {
		return nil, err
	}
	r, err := s.read(resolved)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("run %q not found; run `riff init %s` first", resolved, resolved)
		}
		return nil, err
	}
	return r, nil
}

// read loads and parses agents.json for an exact run name.
func (s *Store) read(name string) (*Run, error) {
	data, err := os.ReadFile(s.AgentsPath(name))
	if err != nil {
		return nil, err
	}
	var r Run
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", s.AgentsPath(name), err)
	}
	if r.Run == "" {
		r.Run = name
	}
	if r.Agents == nil {
		r.Agents = []Agent{}
	}
	return &r, nil
}

// Save writes the registry to agents.json atomically (temp file + rename) so a
// crash mid-write cannot corrupt existing state. Agents always serialize as a
// JSON array, never null.
func (s *Store) Save(r *Run) error {
	if r.Agents == nil {
		r.Agents = []Agent{}
	}
	if err := os.MkdirAll(s.runDir(r.Run), 0o755); err != nil {
		return fmt.Errorf("creating run dir: %w", err)
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding run: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(s.AgentsPath(r.Run), data, 0o644)
}

// Current returns the active run name, or an error if none is set.
func (s *Store) Current() (string, error) {
	data, err := os.ReadFile(s.currentPath())
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("no active run; run `riff init` first")
		}
		return "", err
	}
	name := strings.TrimSpace(string(data))
	if name == "" {
		return "", fmt.Errorf("no active run; run `riff init` first")
	}
	return name, nil
}

// SetCurrent marks name as the active run.
func (s *Store) SetCurrent(name string) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return fmt.Errorf("creating .riff dir: %w", err)
	}
	return writeFileAtomic(s.currentPath(), []byte(name+"\n"), 0o644)
}

// ResolveName returns name if non-empty, else the active run.
func (s *Store) ResolveName(name string) (string, error) {
	if strings.TrimSpace(name) != "" {
		if err := ValidateRunName(name); err != nil {
			return "", err
		}
		return name, nil
	}
	return s.Current()
}

// LogEntry is one recorded handoff (written by `riff send`, read by `riff show`).
// Bytes is the size of the delivered payload; Preview is a short, single-line
// excerpt of it for human-readable listings.
type LogEntry struct {
	Time    string `json:"time"`
	To      string `json:"to"`
	From    string `json:"from,omitempty"`
	Bytes   int    `json:"bytes"`
	Preview string `json:"preview,omitempty"`
}

// TranscriptEntry is one answer explicitly appended by an agent. Unlike
// LogEntry, this stores answer text, not a send/handoff event.
type TranscriptEntry struct {
	Time    string `json:"time"`
	Agent   string `json:"agent"`
	Kind    string `json:"kind"`
	Source  string `json:"source"`
	Bytes   int    `json:"bytes"`
	Preview string `json:"preview,omitempty"`
	Text    string `json:"text"`
}

// AppendLog appends one entry to the run's log.jsonl. The timestamp is stamped
// here (UTC, RFC3339) when the entry does not already carry one.
func (s *Store) AppendLog(runName string, e LogEntry) error {
	if e.Time == "" {
		e.Time = time.Now().UTC().Format(time.RFC3339)
	}
	if err := os.MkdirAll(s.runDir(runName), 0o755); err != nil {
		return fmt.Errorf("creating run dir: %w", err)
	}
	line, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("encoding log entry: %w", err)
	}
	f, err := os.OpenFile(s.LogPath(runName), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("opening log: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("writing log: %w", err)
	}
	return nil
}

// ReadLog returns the run's log entries oldest-first. A missing log is not an
// error — it yields an empty slice (no handoffs recorded yet).
func (s *Store) ReadLog(runName string) ([]LogEntry, error) {
	f, err := os.Open(s.LogPath(runName))
	if err != nil {
		if os.IsNotExist(err) {
			return []LogEntry{}, nil
		}
		return nil, err
	}
	defer f.Close()

	var entries []LogEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e LogEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue // tolerate a half-written trailing line
		}
		entries = append(entries, e)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if entries == nil {
		entries = []LogEntry{}
	}
	return entries, nil
}

// AppendTranscript appends one entry to the run's transcript.jsonl. The
// timestamp is stamped here (UTC, RFC3339) when the entry does not already
// carry one.
func (s *Store) AppendTranscript(runName string, e TranscriptEntry) error {
	if e.Time == "" {
		e.Time = time.Now().UTC().Format(time.RFC3339)
	}
	if err := os.MkdirAll(s.runDir(runName), 0o755); err != nil {
		return fmt.Errorf("creating run dir: %w", err)
	}
	line, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("encoding transcript entry: %w", err)
	}
	f, err := os.OpenFile(s.TranscriptPath(runName), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("opening transcript: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("writing transcript: %w", err)
	}
	return nil
}

// ReadTranscript returns the run's transcript entries oldest-first. A missing
// transcript is not an error; it yields an empty slice.
func (s *Store) ReadTranscript(runName string) ([]TranscriptEntry, error) {
	path := s.TranscriptPath(runName)
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []TranscriptEntry{}, nil
		}
		return nil, err
	}
	defer f.Close()

	var entries []TranscriptEntry
	rd := bufio.NewReader(f)
	for {
		raw, err := rd.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, err
		}
		atEOF := err == io.EOF
		line := strings.TrimSpace(raw)
		if line == "" {
			if atEOF {
				break
			}
			continue
		}
		var e TranscriptEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			if atEOF {
				break // tolerate a half-written trailing line
			}
			return nil, fmt.Errorf("parsing transcript %s: %w", path, err)
		}
		entries = append(entries, e)
		if atEOF {
			break
		}
	}
	if entries == nil {
		entries = []TranscriptEntry{}
	}
	return entries, nil
}

// writeFileAtomic writes data to a sibling temp file and renames it over path,
// so readers never observe a partial write.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once the rename succeeds
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("writing temp file: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("renaming temp file: %w", err)
	}
	return nil
}
