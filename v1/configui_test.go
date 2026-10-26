package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"mark/internal/config"
	"mark/internal/theme"
)

func TestConfig(t *testing.T) {
	dir := t.TempDir()
	if s, w := config.Load(filepath.Join(dir, "none.yaml")); len(w) != 0 || s.SidebarWidth != 24 || s.Theme.Code != "monokai" {
		t.Errorf("missing file: %v %+v", w, s)
	}

	write(t, dir, map[string]string{"bad.yaml": "theme: [unclosed"})
	if s, w := config.Load(filepath.Join(dir, "bad.yaml")); len(w) != 1 || s.Theme.Code != "monokai" {
		t.Errorf("invalid yaml should warn once and keep defaults: %v", w)
	}

	write(t, dir, map[string]string{"c.yaml": `
theme:
  name: my-orchid
themes:
  my-orchid:
    from: orchid
    colors:
      accent: "#ff0000"
      match: not-a-colour
keys:
  quit: [x]
  next_link: ["}", "tab"]
  fly: [z]
layout:
  sidebar_width: 999
  focus: contents
`})
	s, w := config.Load(filepath.Join(dir, "c.yaml"))
	if s.ThemeName != "my-orchid" || s.Theme.Accent != "#ff0000" || s.Theme.Match != theme.Builtin["orchid"].Match || s.Theme.Text != theme.Builtin["orchid"].Text || theme.Builtin["orchid"].Accent == "#ff0000" {
		t.Errorf("colours: %+v", s.Theme.Palette)
	}
	if len(w) != 2 || !strings.Contains(strings.Join(w, ";"), `"fly"`) || !strings.Contains(strings.Join(w, ";"), "match") {
		t.Errorf("warnings: %v", w)
	}
	if s.SidebarWidth != 80 || s.Focus != "contents" {
		t.Errorf("layout: %d %q", s.SidebarWidth, s.Focus)
	}

	// the rebound keys work, the old ones don't, and the key bar shows the new ones
	files := discover("../testdata")
	m := newModel("../testdata", files, "../testdata/index.md", s)
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if m.focus != tocPane {
		t.Errorf("focus = %v", m.focus)
	}
	if cmd := m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}); cmd != nil {
		t.Error("q still quits")
	}
	if cmd := m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}); cmd == nil {
		t.Error("x does not quit")
	}
	if full := ansi.Strip(strings.Join(m.helpLines(200), "\n")); !strings.Contains(full, "} tab") || m.keys.Global.Quit.Help().Key != "x" {
		t.Errorf("help not updated:\n%s", full)
	}

	// reloading applies a new theme and keys, and reports warnings
	send(m, ConfigReloadedMsg{config.Defaults(), []string{"oops"}})
	if !strings.Contains(m.msg, "config: oops") || m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}) == nil {
		t.Errorf("reload: msg %q", m.msg)
	}
}

func TestCustomThemes(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"c.yaml": `
theme:
  name: paper
themes:
  paper:
    from: monochrome
    code: github
    colors: { accent: "#0066cc", match: "#ffd700" }
  neon:
    from: midnight
    markdown: pink
    code: not-a-style
  broken:
    from: nope
`})
	s, w := config.Load(filepath.Join(dir, "c.yaml"))
	if s.ThemeName != "paper" || s.Theme.Accent != "#0066cc" || s.Theme.Code != "github" || s.Theme.Markdown != "dark" {
		t.Errorf("paper theme: %s %+v", s.ThemeName, s.Theme)
	}
	if n := s.Themes["neon"]; n.Markdown != "pink" || n.Code != theme.Builtin["midnight"].Code || n.Accent != theme.Builtin["midnight"].Accent {
		t.Errorf("neon theme: %+v", n)
	}
	if _, ok := s.Themes["broken"]; ok || len(w) != 2 {
		t.Errorf("warnings %v", w)
	}
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", s)
	if custom := m.groups[2]; !slices.Contains(custom, "paper") || !slices.Contains(custom, "neon") || slices.Contains(custom, "slate") {
		t.Errorf("custom group %v", custom)
	}
}

// enter in the picker remembers the theme in the config file; esc doesn't.
func TestPickerRemembers(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	s := config.Defaults()
	s.File = p
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", s)
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	press(m, "t", "down", "esc")
	if _, err := os.Stat(p); err == nil {
		t.Fatal("esc saved the theme")
	}
	press(m, "t", "down")
	picked := m.themeName
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	saved := false
	for _, msg := range runAll(cmd) {
		if msg, ok := msg.(ConfigSavedMsg); ok {
			saved = msg.err == nil
			m.Update(msg)
		}
	}
	if s, _ := config.Load(p); !saved || s.ThemeName != picked || !strings.Contains(m.msg, "saved to") {
		t.Errorf("enter: saved=%v file says %s, picked %s, status %q", saved, s.ThemeName, picked, m.msg)
	}
}

// runAll runs a command and the commands it batches, and returns their messages.
func runAll(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if b, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, runAll(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}
