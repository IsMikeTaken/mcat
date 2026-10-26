package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"mark2/internal/config"
)

func TestHistoryFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mark", "history", "history.json")
	if err := saveHistory(path, "/docs", place{File: "/docs/a.md", Heading: "B", Offset: 3}); err != nil {
		t.Fatal(err)
	}
	if p := readHistory(path)["/docs"]; p.File != "/docs/a.md" || p.Heading != "B" || p.Offset != 3 || p.Seen == 0 {
		t.Fatalf("round trip: %+v", p)
	}
	for i := range historyKeep + 5 {
		saveHistory(path, fmt.Sprintf("/p%d", i), place{})
	}
	if n := len(readHistory(path)); n != historyKeep {
		t.Errorf("history holds %d paths, want %d", n, historyKeep)
	}
	if removed, err := forgetHistory(path); !removed || err != nil {
		t.Fatalf("forget: %v %v", removed, err)
	}
	if _, err := os.Stat(filepath.Dir(path)); err == nil {
		t.Error("the history folder is still there")
	}
	if removed, err := forgetHistory(path); removed || err != nil {
		t.Errorf("forgetting a missing file: %v %v", removed, err)
	}
	write(t, filepath.Dir(path), map[string]string{"history.json": "{}", "notes.txt": "mine"})
	if removed, err := forgetHistory(path); !removed || err != nil {
		t.Fatalf("forget: %v %v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "notes.txt")); err != nil {
		t.Error("a folder with other files in it should stay")
	}
}

// TestHistoryInUI saves the place on quit, finds it again on the next start, opts out, and shows the files in ?.
func TestHistoryInUI(t *testing.T) {
	dir, hist := t.TempDir(), filepath.Join(t.TempDir(), "history.json")
	write(t, dir, map[string]string{"a.md": "# A\n\nfirst", "b.md": "# B\n\n" + strings.Repeat("b\n\n", 20) + "## Deep\n\n" + strings.Repeat("d\n\n", 40)})
	s := config.Defaults()
	s.Remember, s.HistoryFile = true, hist
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), s)
	m.opened = dir
	send(m, tea.WindowSizeMsg{Width: 100, Height: 24})
	m.open(filepath.Join(dir, "b.md"), how{})
	settle(m)
	m.scrollTo(m.doc.Headings[1].Line + 2)
	if err := m.rememberPlace(); err != nil {
		t.Fatal(err)
	}
	last := readHistory(hist)[dir]
	if last.File != filepath.Join(dir, "b.md") || last.Heading != "Deep" || last.Offset != 2 {
		t.Fatalf("saved %+v", last)
	}
	if h := ansi.Strip(strings.Join(m.helpLines(200), "\n")); !strings.Contains(h, "FILES") || !strings.Contains(h, "history  "+hist) || !strings.Contains(h, "config") {
		t.Errorf("? should list the files:\n%s", h)
	}

	m = newModel(dir, discover(dir), last.File, s) // as main does on the next start
	m.resume = &last
	send(m, tea.WindowSizeMsg{Width: 100, Height: 24})
	if m.doc.Path != last.File || m.top() != m.doc.Headings[1].Line+2 {
		t.Fatalf("resumed at %s top %d", m.doc.Path, m.top())
	}

	s.Remember = false // opting out removes the file at once
	m.apply(s)
	if _, err := os.Stat(hist); err == nil || !strings.Contains(m.msg, "removed") {
		t.Fatalf("opt-out kept the history (msg %q)", m.msg)
	}
	if h := ansi.Strip(strings.Join(m.helpLines(200), "\n")); strings.Contains(h, "history ") {
		t.Errorf("? lists the history while it is off:\n%s", h)
	}
	if err := m.rememberPlace(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(hist); err == nil {
		t.Error("quitting with history off wrote it again")
	}
}

func TestEditorHistory(t *testing.T) {
	c, _ := editorAt(t, "history:\n  remember: true\n")
	hist := filepath.Join(t.TempDir(), "history.json")
	write(t, filepath.Dir(hist), map[string]string{"history.json": "{}"})
	c.s.HistoryFile = hist
	c.at("remember")
	if c.remember != "on" {
		t.Fatalf("remember row shows %q", c.remember)
	}
	c.step(1)
	if d := c.snapshot(); d.Remember != "off" || d.Popup != "on" { // B4: kept in the draft too
		t.Errorf("draft has remember %q popup %q", d.Remember, d.Popup)
	}
	if err := c.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(hist); err == nil || c.s.Remember {
		t.Error("saving remember off should delete the history")
	}
	if b, _ := os.ReadFile(c.path); !strings.Contains(string(b), "remember: false") {
		t.Errorf("config not written:\n%s", b)
	}
}

// A history file holding null (or broken JSON) is an empty history, and saving over it works.
func TestHistoryNull(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	os.WriteFile(path, []byte("null"), 0o644)
	if err := saveHistory(path, "/docs", place{File: "/docs/a.md"}); err != nil {
		t.Fatal(err)
	}
	if p := readHistory(path)["/docs"]; p.File != "/docs/a.md" {
		t.Errorf("after null: %+v", p)
	}
}
