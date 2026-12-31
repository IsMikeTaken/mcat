package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/IsMikeTaken/mcat/internal/theme"
)

func TestExampleConfig(t *testing.T) {
	if _, w := Load("../../config.example.yaml"); len(w) != 0 {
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
	s, w := Load(filepath.Join(dir, "c.yaml"))
	if s.ThemeName != "neon" || s.Theme.Accent != "#ff29d4" || s.Theme.Text != theme.Builtin["midnight"].Text {
		t.Errorf("neon: %s %+v", s.ThemeName, s.Theme.Palette)
	}
	if q := s.Themes["neon-quiet"]; q.Accent != "#ff29d4" || q.Match != "#faff00" {
		t.Errorf("a copy of a theme file: %+v", q.Palette)
	}
	if s.Themes["twice"].Accent != theme.Builtin["grove"].Accent {
		t.Error("the theme file should win over themes: in the config")
	}
	if _, ok := s.Themes["broken"]; ok || len(w) != 2 || !strings.Contains(w[0], "broken.yaml") || !strings.Contains(w[1], "twice") {
		t.Errorf("warnings: %v", w)
	}
	if got := ThemesDir([]string{filepath.Join(dir, "c.yaml"), ".mcat.yaml"}); got != filepath.Join(dir, "themes") {
		t.Errorf("themesDir = %s", got)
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
	s, w := Load(filepath.Join(dir, "c.yaml"))
	all := strings.Join(w, "\n")
	for _, want := range []string{"theme.colors is not allowed", "orchid is built in", "copies itself"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing warning %q in:\n%s", want, all)
		}
	}
	if s.Theme.Accent != theme.Builtin["orchid"].Accent || s.Themes["orchid"].Accent != theme.Builtin["orchid"].Accent {
		t.Error("a built-in theme was changed")
	}
	if c := s.Themes["copy-of-copy"]; c.Accent != "#222222" || c.Code != "monokai" || c.Text != theme.Builtin["slate"].Text {
		t.Errorf("copy of a copy: %+v", c)
	}
	if _, ok := s.Themes["loop-a"]; ok {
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
	warm, plain := s.Themes["warm"].Resolved(), s.Themes["plain"].Resolved()
	if warm.Accent != "#ff8800" || warm.H1 != "#ffffff" || warm.Syntax.Keyword != "#00ff00" || warm.Text != emberTokens.Text || warm.Link != emberTokens.Link {
		t.Errorf("warm: %+v", warm)
	}
	if plain.Surface != "#111111" || plain.Accent != theme.Builtin["orchid"].Accent {
		t.Errorf("tokens over a derived theme: %+v", plain)
	}
	if len(w) != 3 || !strings.Contains(strings.Join(w, ";"), `"syntax.nope"`) || !strings.Contains(strings.Join(w, ";"), `"shiny"`) {
		t.Errorf("warnings: %v", w)
	}
	if !theme.NewStyles(s.Themes["warm"], false, false).Generated {
		t.Error("a copy of ember with tokens should still generate its markdown")
	}
}
