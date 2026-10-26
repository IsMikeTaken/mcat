package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mark2/internal/keys"
)

// A local config is read over the global one: what it sets wins, the rest of the global one stays.
func TestLayeredConfig(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"global.yaml": "theme:\n  name: orchid\nthemes:\n  mine:\n    from: slate\nkeys:\n  quit: [x]\nlayout:\n  sidebar_width: 30\n",
		"local.yaml":  "theme:\n  name: slate\nthemes:\n  ours:\n    from: grove\nlayout:\n  focus: document\n",
		"broken.yaml": "theme: [unclosed",
	})
	g, l := filepath.Join(dir, "global.yaml"), filepath.Join(dir, "local.yaml")
	s, w := loadConfig(g, l)
	if len(w) != 0 || s.themeName != "slate" || s.sidebarWidth != 30 || s.focus != "document" || keys.First(s.keys.Global.Quit) != "x" {
		t.Errorf("layered: %v %s width=%d focus=%s", w, s.themeName, s.sidebarWidth, s.focus)
	}
	if _, ok := s.themes["mine"]; !ok {
		t.Error("the global file's custom theme was lost")
	}
	if _, ok := s.themes["ours"]; !ok {
		t.Error("the local file's custom theme was lost")
	}
	// a broken local file is skipped with a warning naming it; the global one still applies
	s, w = loadConfig(g, filepath.Join(dir, "broken.yaml"))
	if len(w) != 1 || !strings.Contains(w[0], "broken.yaml") || s.themeName != "orchid" {
		t.Errorf("broken local file: %v %s", w, s.themeName)
	}
}

func TestSetConfig(t *testing.T) {
	dir := t.TempDir()
	example, err := os.ReadFile("../config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "config.yaml")
	write(t, dir, map[string]string{"config.yaml": string(example)})
	if err := setConfig(p, []string{"theme", "name"}, "slate"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	s, w := loadConfig(p)
	if len(w) != 0 || s.themeName != "slate" {
		t.Errorf("after saving: %v %s", w, s.themeName)
	}
	for _, kept := range []string{"# mark config.", "# Press t in mark", "# themes/neon.yaml:", "sidebar_width"} {
		if !strings.Contains(string(b), kept) {
			t.Errorf("lost %q:\n%s", kept, b)
		}
	}

	// a missing file and folder are created; values keep their type, and # needs quoting
	q := filepath.Join(dir, "new", "mark", "config.yaml")
	if err := setConfig(q, []string{"themes", "x", "colors", "accent"}, "#ff0000"); err != nil {
		t.Fatal(err)
	}
	if err := setConfig(q, []string{"layout", "sidebar_width"}, 40); err != nil {
		t.Fatal(err)
	}
	if s, w := loadConfig(q); len(w) != 0 || s.themes["x"].Accent != "#ff0000" || s.sidebarWidth != 40 {
		t.Errorf("new file: %v %+v", w, s.themes["x"])
	}

	// an empty section, a file of comments only
	write(t, dir, map[string]string{"empty.yaml": "# just a comment\ntheme:\n"})
	e := filepath.Join(dir, "empty.yaml")
	if err := setConfig(e, []string{"theme", "name"}, "slate"); err != nil {
		t.Fatal(err)
	}
	if s, _ := loadConfig(e); s.themeName != "slate" {
		t.Errorf("empty section: %s", s.themeName)
	}

	// a key in the way that isn't a section: an error, and the file as it was
	write(t, dir, map[string]string{"bad.yaml": "theme: 5\n"})
	bad := filepath.Join(dir, "bad.yaml")
	if err := setConfig(bad, []string{"theme", "name"}, "slate"); err == nil {
		t.Error("theme: 5 should not take a name")
	}
	if b, _ := os.ReadFile(bad); string(b) != "theme: 5\n" {
		t.Errorf("a failed save changed the file: %q", b)
	}
	if err := setConfig("", []string{"theme", "name"}, "x"); err == nil {
		t.Error("no path should be an error")
	}
}

// enter in the picker remembers the theme in the config file; esc doesn't.
func TestPickerRemembers(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	s := defaultSettings()
	s.file = p
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", s)
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	press(m, "t", "down", "esc")
	if _, err := os.Stat(p); err == nil {
		t.Fatal("esc saved the theme")
	}
	press(m, "t", "down")
	picked := m.themeName
	_, cmd := m.Update(kp("enter"))
	saved := false
	for _, msg := range runAll(cmd) {
		if msg, ok := msg.(ConfigSavedMsg); ok {
			saved = msg.err == nil
			m.Update(msg)
		}
	}
	if s, _ := loadConfig(p); !saved || s.themeName != picked || !strings.Contains(m.msg, "saved to") {
		t.Errorf("enter: saved=%v file says %s, picked %s, status %q", saved, s.themeName, picked, m.msg)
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

// mark --config writes a starter file (v1/scaffold.go, kept in testdata by mark's TestScaffold): mark2
// reads it too, as written and with every key action uncommented.
func TestMarkStarterFile(t *testing.T) {
	const golden = "../testdata/config/mark-starter.yaml"
	b, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	s, w := loadConfig(golden)
	if len(w) != 0 || s.themeName != "orchid" {
		t.Errorf("mark's starter file in mark2: %v %s", w, s.themeName)
	}
	open := regexp.MustCompile(`(?m)^  # ([a-z_]+: \[)`).ReplaceAllString(string(b), "  $1")
	dir := t.TempDir()
	write(t, dir, map[string]string{"open.yaml": open})
	if _, w := loadConfig(filepath.Join(dir, "open.yaml")); len(w) != 0 {
		t.Errorf("mark's key actions in mark2: %v", w)
	}
}

// A theme the config names that doesn't exist, and your themes that can't be built, are orphans; removing
// them takes theme.name out of its file (keeping the comments above it) and deletes broken theme files.
func TestOrphanThemes(t *testing.T) {
	dir := t.TempDir()
	global, local := filepath.Join(dir, "config.yaml"), filepath.Join(dir, ".mark.yaml")
	write(t, dir, map[string]string{
		"config.yaml": "# top\ntheme:\n  # the theme to start with\n  name: folio # gone\nthemes:\n  ok:\n    from: slate\n  old:\n    from: tokyo-night\nlayout:\n  sidebar_width: 30\n",
		".mark.yaml":  "themes:\n  loop-a:\n    from: loop-b\n  loop-b:\n    from: loop-a\n",
	})
	write(t, filepath.Join(dir, "themes"), map[string]string{"neon.yaml": "from: tokyo-night\n", "quiet.yaml": "from: neon\n", "fine.yaml": "from: ember\n"})
	s, _ := loadConfig(global, local)
	var got []string
	for _, o := range s.orphans {
		got = append(got, o.String())
	}
	want := []string{"themes: loop-a in " + local, "themes: loop-b in " + local, "theme file " + filepath.Join(dir, "themes", "neon.yaml"),
		"themes: old in " + global, "theme file " + filepath.Join(dir, "themes", "quiet.yaml"), "theme.name: folio in " + global}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("orphans:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if err := removeOrphans(s.orphans); err != nil {
		t.Fatal(err)
	}
	s, w := loadConfig(global, local)
	if len(s.orphans) != 0 || len(w) != 0 || s.themes["ok"].Accent == "" || s.themes["fine"].Accent == "" || s.sidebarWidth != 30 {
		b, _ := os.ReadFile(global)
		t.Errorf("after removing: %v %v %d %+v\n%s", s.orphans, w, s.sidebarWidth, s.themes["ok"].Palette, b)
	}
	b, _ := os.ReadFile(global)
	if strings.Contains(string(b), "folio") || strings.Contains(string(b), "old:") || !strings.Contains(string(b), "# the theme to start with") ||
		!strings.Contains(string(b), "# top") || strings.Contains(string(b), "{}") {
		t.Errorf("config after removing:\n%s", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "themes", "neon.yaml")); err == nil {
		t.Error("the broken theme file is still there")
	}
	if err := unsetConfig(global, []string{"no", "such"}); err != nil {
		t.Errorf("removing what isn't there: %v", err)
	}
}

// Writing a symlinked config replaces the file it points to and keeps the link.
func TestWriteAtomicKeepsSymlink(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "dotfiles", "config.yaml"), filepath.Join(dir, "config.yaml")
	os.MkdirAll(filepath.Dir(real), 0o755)
	os.WriteFile(real, []byte("old\n"), 0o600)
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if err := writeAtomic(link, []byte("new\n")); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced by a file")
	}
	if b, _ := os.ReadFile(real); string(b) != "new\n" {
		t.Errorf("target holds %q", b)
	}
	if fi, _ := os.Stat(real); fi.Mode().Perm() != 0o600 {
		t.Errorf("target mode %v, want 0600 kept", fi.Mode().Perm())
	}
}
