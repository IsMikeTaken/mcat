package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/config"
)

func TestEditor(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "code -w")
	if c, err := editorCmd("a.md", 0); err != nil || strings.Join(c.Args, " ") != "code -w a.md" {
		t.Errorf("EDITOR: %v %v", c, err)
	}
	t.Setenv("VISUAL", "hx")
	if c, _ := editorCmd("a.md", 0); strings.Join(c.Args, " ") != "hx a.md" {
		t.Errorf("VISUAL should win: %v", c.Args)
	}

	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# Before"})
	m := newModel("", nil, filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 80, Height: 20})
	write(t, dir, map[string]string{"a.md": "# After"})
	send(m, FileModifiedMsg{path: filepath.Join(dir, "a.md")})
	if !strings.Contains(strings.Join(m.doc.Plain, "\n"), "After") || !strings.Contains(m.msg, "reloaded") {
		t.Errorf("not reloaded: %q", m.msg)
	}
}

func TestEditorLine(t *testing.T) {
	t.Setenv("VISUAL", "")
	for editor, want := range map[string]string{
		"nvim": "nvim +12 a.md", "code -w": "code -w --goto a.md:12", "zed": "zed a.md:12", "unknown-ed": "unknown-ed a.md",
	} {
		t.Setenv("EDITOR", editor)
		if c, _ := editorCmd("a.md", 12); strings.Join(c.Args, " ") != want {
			t.Errorf("%s: %v, want %s", editor, c.Args, want)
		}
	}
}
