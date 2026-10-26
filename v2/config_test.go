package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"mark2/internal/theme"
)

func TestConfig(t *testing.T) {
	dir := t.TempDir()
	if s, w := loadConfig(filepath.Join(dir, "none.yaml")); len(w) != 0 || s.sidebarWidth != 24 || s.themeName != "ember" {
		t.Errorf("missing file: %v %+v", w, s)
	}

	write(t, dir, map[string]string{"bad.yaml": "theme: [unclosed"})
	if s, w := loadConfig(filepath.Join(dir, "bad.yaml")); len(w) != 1 || s.themeName != "ember" {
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
	s, w := loadConfig(filepath.Join(dir, "c.yaml"))
	if s.themeName != "my-orchid" || s.theme.Accent != "#ff0000" || s.theme.Match != theme.Builtin["orchid"].Match || s.theme.Text != theme.Builtin["orchid"].Text || theme.Builtin["orchid"].Accent == "#ff0000" {
		t.Errorf("colours: %+v", s.theme.Palette)
	}
	if len(w) != 2 || !strings.Contains(strings.Join(w, ";"), `"fly"`) || !strings.Contains(strings.Join(w, ";"), "match") {
		t.Errorf("warnings: %v", w)
	}
	if s.sidebarWidth != 80 || s.focus != "contents" {
		t.Errorf("layout: %d %q", s.sidebarWidth, s.focus)
	}

	// the rebound keys work, the old ones don't, and the key bar shows the new ones
	files := discover("../testdata")
	m := newModel("../testdata", files, "../testdata/index.md", s)
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if m.focus != tocPane {
		t.Errorf("focus = %v", m.focus)
	}
	if cmd := m.key(kp("q")); cmd != nil {
		t.Error("q still quits")
	}
	if cmd := m.key(kp("x")); cmd == nil {
		t.Error("x does not quit")
	}
	if full := ansi.Strip(strings.Join(m.helpLines(200), "\n")); !strings.Contains(full, "} tab") || m.keys.Global.Quit.Help().Key != "x" {
		t.Errorf("help not updated:\n%s", full)
	}

	// reloading applies a new theme and keys, and reports warnings
	send(m, ConfigReloadedMsg{defaultSettings(), []string{"oops"}})
	if !strings.Contains(m.msg, "config: oops") || m.key(kp("q")) == nil {
		t.Errorf("reload: msg %q", m.msg)
	}
}

func TestExampleConfig(t *testing.T) {
	if _, w := loadConfig("../config.example.yaml"); len(w) != 0 {
		t.Errorf("config.example.yaml has problems: %v", w)
	}
}

// Your themes are files in the themes folder beside the first config: named after the file, copied
// like any theme, with hsl() colours; a file wins over themes: in a config, and a broken one is skipped.
func TestThemeFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"c.yaml": "theme:\n  name: neon\nthemes:\n  twice:\n    from: slate\n"})
	write(t, filepath.Join(dir, "themes"), map[string]string{
		"neon.yaml":       "from: midnight\ncolors:\n  accent: hsl(312 100% 58%)\n",
		"neon-quiet.yaml": "from: neon\ncolors:\n  match: \"#faff00\"\n",
		"twice.yaml":      "from: grove\n",
		"broken.yaml":     "from: [\n",
		".mark-1.yaml":    "from: [\n", // a save in progress
		"notes.txt":       "not a theme",
	})
	s, w := loadConfig(filepath.Join(dir, "c.yaml"))
	if s.themeName != "neon" || s.theme.Accent != "#ff29d4" || s.theme.Text != theme.Builtin["midnight"].Text {
		t.Errorf("neon: %s %+v", s.themeName, s.theme.Palette)
	}
	if q := s.themes["neon-quiet"]; q.Accent != "#ff29d4" || q.Match != "#faff00" {
		t.Errorf("a copy of a theme file: %+v", q.Palette)
	}
	if s.themes["twice"].Accent != theme.Builtin["grove"].Accent {
		t.Error("the theme file should win over themes: in the config")
	}
	if _, ok := s.themes["broken"]; ok || len(w) != 2 || !strings.Contains(w[0], "broken.yaml") || !strings.Contains(w[1], "twice") {
		t.Errorf("warnings: %v", w)
	}
	if got := themesDir([]string{filepath.Join(dir, "c.yaml"), ".mark.yaml"}); got != filepath.Join(dir, "themes") {
		t.Errorf("themesDir = %s", got)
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
	s, w := loadConfig(filepath.Join(dir, "c.yaml"))
	if s.themeName != "paper" || s.theme.Accent != "#0066cc" || s.theme.Code != "github" || s.theme.Markdown != "dark" {
		t.Errorf("paper theme: %s %+v", s.themeName, s.theme)
	}
	if n := s.themes["neon"]; n.Markdown != "pink" || n.Code != theme.Builtin["midnight"].Code || n.Accent != theme.Builtin["midnight"].Accent {
		t.Errorf("neon theme: %+v", n)
	}
	if _, ok := s.themes["broken"]; ok || len(w) != 2 {
		t.Errorf("warnings %v", w)
	}
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", s)
	if custom := m.groups[2]; !slices.Contains(custom, "paper") || !slices.Contains(custom, "neon") || slices.Contains(custom, "slate") {
		t.Errorf("custom group %v", custom)
	}
}

func TestThemesAreCopiedNotChanged(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"c.yaml": `
theme:
  name: orchid
  colors: { accent: "#000000" }
themes:
  orchid:
    colors: { accent: "#111111" }
  base-copy:
    from: slate
    colors: { accent: "#222222" }
  copy-of-copy:
    from: base-copy
    code: monokai
  loop-a: { from: loop-b }
  loop-b: { from: loop-a }
`})
	s, w := loadConfig(filepath.Join(dir, "c.yaml"))
	all := strings.Join(w, "\n")
	for _, want := range []string{"theme.colors is not allowed", "orchid is built in", "copies itself"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing warning %q in:\n%s", want, all)
		}
	}
	if s.theme.Accent != theme.Builtin["orchid"].Accent || s.themes["orchid"].Accent != theme.Builtin["orchid"].Accent {
		t.Error("a built-in theme was changed")
	}
	if c := s.themes["copy-of-copy"]; c.Accent != "#222222" || c.Code != "monokai" || c.Text != theme.Builtin["slate"].Text {
		t.Errorf("copy of a copy: %+v", c)
	}
	if _, ok := s.themes["loop-a"]; ok {
		t.Error("looping theme was built")
	}
}

// tokens: under a custom theme lays design tokens over the copied theme; mistakes are reported.
func TestThemeTokens(t *testing.T) {
	s, w := loadConfigFrom(t, `
themes:
  warm:
    from: ember
    tokens:
      accent: "#ff8800"
      h1: "#ffffff"
      syntax:
        keyword: "#00ff00"
        nope: "#000000"
      shiny: "#123456"
      link: "blue"
  plain:
    from: orchid
    tokens:
      surface: "#111111"
`)
	warm, plain := s.themes["warm"].Resolved(), s.themes["plain"].Resolved()
	if warm.Accent != "#ff8800" || warm.H1 != "#ffffff" || warm.Syntax.Keyword != "#00ff00" || warm.Text != emberTokens.Text || warm.Link != emberTokens.Link {
		t.Errorf("warm: %+v", warm)
	}
	if plain.Surface != "#111111" || plain.Accent != theme.Builtin["orchid"].Accent {
		t.Errorf("tokens over a derived theme: %+v", plain)
	}
	if len(w) != 3 || !strings.Contains(strings.Join(w, ";"), `"syntax.nope"`) || !strings.Contains(strings.Join(w, ";"), `"shiny"`) {
		t.Errorf("warnings: %v", w)
	}
	if !theme.NewStyles(s.themes["warm"], false, false).Generated {
		t.Error("a copy of ember with tokens should still generate its markdown")
	}
}
