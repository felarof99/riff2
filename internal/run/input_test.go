package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveInputText(t *testing.T) {
	got, err := ResolveInput(InputSource{Text: "hi there", HasText: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "hi there" {
		t.Errorf("got %q, want %q", got, "hi there")
	}
}

func TestResolveInputEmptyTextIsValid(t *testing.T) {
	// --text "" is an explicit (if empty) choice — HasText distinguishes it from
	// "no source given".
	got, err := ResolveInput(InputSource{Text: "", HasText: true}, nil)
	if err != nil {
		t.Fatalf("empty --text should be valid: %v", err)
	}
	if got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestResolveInputFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "payload.txt")
	if err := os.WriteFile(p, []byte("from file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveInput(InputSource{File: p}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "from file\n" {
		t.Errorf("got %q", got)
	}
}

func TestResolveInputStdin(t *testing.T) {
	got, err := ResolveInput(InputSource{Stdin: true}, strings.NewReader("piped"))
	if err != nil {
		t.Fatal(err)
	}
	if got != "piped" {
		t.Errorf("got %q, want piped", got)
	}
}

func TestResolveInputErrors(t *testing.T) {
	// Zero sources.
	if _, err := ResolveInput(InputSource{}, nil); err == nil {
		t.Error("no source should error")
	}
	// Two sources.
	if _, err := ResolveInput(InputSource{HasText: true, Stdin: true}, strings.NewReader("x")); err == nil {
		t.Error("two sources should error")
	}
	// Missing file.
	if _, err := ResolveInput(InputSource{File: "/no/such/file"}, nil); err == nil {
		t.Error("missing file should error")
	}
}

func TestPreview(t *testing.T) {
	if got := Preview("  hello\nworld  ", 0); got != "hello world" {
		t.Errorf("got %q, want %q", got, "hello world")
	}
	if got := Preview("abcdefghij", 5); got != "abcd…" {
		t.Errorf("got %q, want %q", got, "abcd…")
	}
	if got := Preview("short", 100); got != "short" {
		t.Errorf("got %q, want short", got)
	}
}
