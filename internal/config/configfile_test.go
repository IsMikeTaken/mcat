package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/IsMikeTaken/mcat/internal/keys"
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
	s, w := Load(g, l)
	if len(w) != 0 || s.ThemeName != "slate" || s.SidebarWidth != 30 || s.Focus != "document" || keys.First(s.Keys.Global.Quit) != "x" {
		t.Errorf("layered: %v %s width=%d focus=%s", w, s.ThemeName, s.SidebarWidth, s.Focus)
	}
	if _, ok := s.Themes["mine"]; !ok {
		t.Error("the global file's custom theme was lost")
	}
	if _, ok := s.Themes["ours"]; !ok {
		t.Error("the local file's custom theme was lost")
	}
	// a broken local file is skipped with a warning naming it; the global one still applies
	s, w = Load(g, filepath.Join(dir, "broken.yaml"))
	if len(w) != 1 || !strings.Contains(w[0], "broken.yaml") || s.ThemeName != "orchid" {
		t.Errorf("broken local file: %v %s", w, s.ThemeName)
	}
}

func TestSetConfig(t *testing.T) {
	dir := t.TempDir()
	example, err := os.ReadFile("../../config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "config.yaml")
	write(t, dir, map[string]string{"config.yaml": string(example)})
	if err := Set(p, []string{"theme", "name"}, "slate"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	s, w := Load(p)
	if len(w) != 0 || s.ThemeName != "slate" {
		t.Errorf("after saving: %v %s", w, s.ThemeName)
	}
	for _, kept := range []string{"# mcat config.", "# Press t in mcat", "# themes/neon.yaml:", "sidebar_width"} {
		if !strings.Contains(string(b), kept) {
			t.Errorf("lost %q:\n%s", kept, b)
		}
	}

	// a missing file and folder are created; values keep their type, and # needs quoting
	q := filepath.Join(dir, "new", "mcat", "config.yaml")
	if err := Set(q, []string{"themes", "x", "colors", "accent"}, "#ff0000"); err != nil {
		t.Fatal(err)
	}
	if err := Set(q, []string{"layout", "sidebar_width"}, 40); err != nil {
		t.Fatal(err)
	}
	if s, w := Load(q); len(w) != 0 || s.Themes["x"].Accent != "#ff0000" || s.SidebarWidth != 40 {
		t.Errorf("new file: %v %+v", w, s.Themes["x"])
	}

	// an empty section, a file of comments only
	write(t, dir, map[string]string{"empty.yaml": "# just a comment\ntheme:\n"})
	e := filepath.Join(dir, "empty.yaml")
	if err := Set(e, []string{"theme", "name"}, "slate"); err != nil {
		t.Fatal(err)
	}
	if s, _ := Load(e); s.ThemeName != "slate" {
		t.Errorf("empty section: %s", s.ThemeName)
	}

	// a key in the way that isn't a section: an error, and the file as it was
	write(t, dir, map[string]string{"bad.yaml": "theme: 5\n"})
	bad := filepath.Join(dir, "bad.yaml")
	if err := Set(bad, []string{"theme", "name"}, "slate"); err == nil {
		t.Error("theme: 5 should not take a name")
	}
	if b, _ := os.ReadFile(bad); string(b) != "theme: 5\n" {
		t.Errorf("a failed save changed the file: %q", b)
	}
	if err := Set("", []string{"theme", "name"}, "x"); err == nil {
		t.Error("no path should be an error")
	}
}

func TestOrphanThemes(t *testing.T) {
	dir := t.TempDir()
	global, local := filepath.Join(dir, "config.yaml"), filepath.Join(dir, ".mcat.yaml")
	write(t, dir, map[string]string{
		"config.yaml": "# top\ntheme:\n  # the theme to start with\n  name: folio # gone\nthemes:\n  ok:\n    from: slate\n  old:\n    from: tokyo-night\nlayout:\n  sidebar_width: 30\n",
		".mcat.yaml":  "themes:\n  loop-a:\n    from: loop-b\n  loop-b:\n    from: loop-a\n",
	})
	write(t, filepath.Join(dir, "themes"), map[string]string{"neon.yaml": "from: tokyo-night\n", "quiet.yaml": "from: neon\n", "fine.yaml": "from: ember\n"})
	s, _ := Load(global, local)
	var got []string
	for _, o := range s.Orphans {
		got = append(got, o.String())
	}
	want := []string{"themes: loop-a in " + local, "themes: loop-b in " + local, "theme file " + filepath.Join(dir, "themes", "neon.yaml"),
		"themes: old in " + global, "theme file " + filepath.Join(dir, "themes", "quiet.yaml"), "theme.name: folio in " + global}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("orphans:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if err := RemoveOrphans(s.Orphans); err != nil {
		t.Fatal(err)
	}
	s, w := Load(global, local)
	if len(s.Orphans) != 0 || len(w) != 0 || s.Themes["ok"].Accent == "" || s.Themes["fine"].Accent == "" || s.SidebarWidth != 30 {
		b, _ := os.ReadFile(global)
		t.Errorf("after removing: %v %v %d %+v\n%s", s.Orphans, w, s.SidebarWidth, s.Themes["ok"].Palette, b)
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
	target, link := filepath.Join(dir, "dotfiles", "config.yaml"), filepath.Join(dir, "config.yaml")
	os.MkdirAll(filepath.Dir(target), 0o755)
	os.WriteFile(target, []byte("old\n"), 0o600)
	if err := os.Symlink(target, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if err := WriteAtomic(link, []byte("new\n")); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced by a file")
	}
	if b, _ := os.ReadFile(target); string(b) != "new\n" {
		t.Errorf("target holds %q", b)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(target); fi.Mode().Perm() != 0o600 {
			t.Errorf("target mode %v, want 0600 kept", fi.Mode().Perm())
		}
	}
}

func TestApplyValidatesBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	themePath := filepath.Join(dir, "themes", "custom.yaml")
	const original = "theme: {name: ember}\n"
	write(t, dir, map[string]string{"config.yaml": original})
	err := Apply([]Edit{
		{themePath, []string{"from"}, "ember"},
		{path, []string{"theme", "name"}, "custom"},
	}, func(load func(...string) (Settings, []string)) error {
		if s, warnings := load(path); s.ThemeName != "custom" || len(warnings) != 0 {
			t.Errorf("preview could not resolve staged theme: %s %v", s.ThemeName, warnings)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != original {
			t.Errorf("validation can observe an uncommitted config write: %q %v", b, err)
		}
		if _, err := os.Stat(themePath); !os.IsNotExist(err) {
			t.Errorf("validation can see the new theme on disk: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if s, warnings := Load(path); s.ThemeName != "custom" || len(warnings) != 0 {
		t.Fatalf("committed settings: %s %v", s.ThemeName, warnings)
	}
}
