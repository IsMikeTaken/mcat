package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/history"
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

	m = newModel(dir, discover(dir), last.File, s) // as Run does on the next start
	m.resume = &last
	send(m, tea.WindowSizeMsg{Width: 100, Height: 24})
	if m.doc.Path != last.File || m.top() != m.doc.Headings[1].Line+2 {
		t.Fatalf("resumed at %s top %d", m.doc.Path, m.top())
	}

	s.Remember, s.ForgetHistory = false, true // opting out removes the file at once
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
	if _, err := os.Stat(hist); err != nil || c.s.Remember {
		t.Error("a local remember off must keep the history")
	}
	if b, _ := os.ReadFile(c.path); !strings.Contains(string(b), "remember: false") {
		t.Errorf("config not written:\n%s", b)
	}
}

// Only the global config's "remember: false" deletes the history; a project's own file must not.
func TestForgetHistoryOnlyFromGlobal(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"on.yaml": "history:\n  remember: true\n", "off.yaml": "history:\n  remember: false\n", "none.yaml": "",
	})
	for _, c := range []struct {
		global, local string
		forget        bool
	}{
		{"on", "off", false}, {"none", "off", false}, {"none", "on", false}, {"none", "none", false},
		{"off", "none", true}, {"off", "on", false},
	} {
		s, _ := config.Load(filepath.Join(dir, c.global+".yaml"), filepath.Join(dir, c.local+".yaml"))
		if s.ForgetHistory != c.forget {
			t.Errorf("global %s, local %s: forget %v", c.global, c.local, s.ForgetHistory)
		}
	}
}

func TestBackKeepsPlace(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# A\n\n" + strings.Repeat("a\n\n", 40), "b.md": "# B\n"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 24})
	m.scrollTo(30)
	m.follow("b.md")
	settle(m)
	m.back()
	settle(m)
	if m.doc.Path != filepath.Join(dir, "a.md") || m.top() != 30 {
		t.Errorf("back to %s top %d, want a.md top 30", m.doc.Path, m.top())
	}
}

func TestJumpToRepeatedHeading(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# A\n\n## Setup\n\n" + strings.Repeat("a\n\n", 20) + "## Setup\n\n" + strings.Repeat("b\n\n", 40)})
	m := newModel("", nil, filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 24})
	m.jump("setup-1")
	if m.top() != m.doc.Headings[2].Line {
		t.Errorf("top %d, want %d (msg %q)", m.top(), m.doc.Headings[2].Line, m.msg)
	}
}

func TestEditorGlobalOptOutDeletesHistory(t *testing.T) {
	c, _ := editorAt(t, "history:\n  remember: true\n")
	c.path = c.files[0] // as mcat --config -g
	hist := filepath.Join(t.TempDir(), "history.json")
	write(t, filepath.Dir(hist), map[string]string{"history.json": "{}"})
	c.s.HistoryFile = hist
	c.at("remember")
	c.step(1)
	if err := c.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(hist); err == nil {
		t.Error("turning history off globally should delete it")
	}
}
