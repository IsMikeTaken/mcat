package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"mark/internal/config"
	"mark/internal/history"
)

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
	last := history.Read(hist)[dir]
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
