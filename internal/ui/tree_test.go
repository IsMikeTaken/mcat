package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/config"
)

func TestTree(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	var names []string
	for _, r := range m.rows {
		names = append(names, r.path)
	}
	if want := "config edge-cases guide mermaid reference index.md README.markdown"; strings.Join(names, " ") != want {
		t.Fatalf("collapsed tree = %v", names)
	}
	m.files.selectItem(2) // guide/
	press(m, "enter")
	if !m.rows[2].open || m.rows[3].path != "guide/architecture" {
		t.Fatalf("guide did not open: %v", m.rows[3].path)
	}
	press(m, "h")
	if m.rows[2].open {
		t.Error("h did not close the folder")
	}
	// following a link into a closed folder reveals the file
	m.follow("reference/api.md")
	settle(m)
	if m.files.mark < 0 || m.rows[m.files.mark].path != "reference/api.md" {
		t.Errorf("opened file not marked in tree")
	}
	for _, r := range m.rows {
		if w := ansi.StringWidth(r.label()); w+5 > m.layoutSideW() {
			t.Errorf("label %q truncated", r.path)
		}
	}
}

// TestSidebarList: the files pane is a bubbles list moving a page at a time; rebound keys and clicks work.
func TestSidebarList(t *testing.T) {
	s := config.Defaults()
	if w := s.Keys.Rebind(map[string][]string{"down": {"J"}}); len(w) > 0 {
		t.Fatal(w)
	}
	m := newModel("testdata", discover("testdata"), "testdata/index.md", s)
	send(m, tea.WindowSizeMsg{Width: 90, Height: 16})
	press(m, "1")
	m.files.selectItem(0)
	press(m, "enter") // open the first folder: more rows than a page
	start := m.files.cur()
	press(m, "J")
	if m.files.cur() != start+1 {
		t.Fatalf("rebound down: cursor %d, want %d", m.files.cur(), start+1)
	}
	if m.files.count() <= m.files.height {
		t.Fatalf("%d rows fit one page of %d: the test needs more", m.files.count(), m.files.height)
	}
	press(m, "pgdown")
	if m.files.top() == 0 {
		t.Error("page down should show the next page")
	}
	f, _, _ := m.layout()
	fi := f.inner()
	i := m.files.top() + 1
	for m.rows[i].dir {
		i++
	}
	send(m, tea.MouseClickMsg{X: fi.x + 2, Y: fi.y + i - m.files.top(), Button: tea.MouseLeft})
	if want := filepath.Join("testdata", filepath.FromSlash(m.rows[i].path)); m.doc.Path != want {
		t.Errorf("click on row %d opened %s, want %s", i, m.doc.Path, want)
	}
}

func TestTreeKeyboardPreviewsMDX(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"a.md":     "# Start\n",
		"b.MDX":    "import { Note } from './components'\n\n# Guide\n\n<Note />\n\n[Start](a.md)\n",
		"sub/c.md": "# Nested\n",
	})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 24})
	press(m, "1")
	m.Update(kp("down"))
	if m.fg == nil || filepath.Base(m.fg.key.path) != "b.MDX" {
		t.Fatal("moving down should start the MDX preview")
	}
	// Move back to the folder before the render completes.
	m.Update(kp("home"))
	settle(m)
	if filepath.Base(m.doc.Path) != "b.MDX" || m.focus != filesPane || m.rows[m.files.cur()].path != "sub" || m.rows[m.files.cur()].open {
		t.Fatal("a late preview moved the cursor or opened the folder")
	}
	press(m, "down", "down")
	if m.focus != filesPane || filepath.Base(m.doc.Path) != "b.MDX" || len(m.doc.Headings) != 1 || m.doc.Headings[0].Title != "Guide" || len(m.doc.Links) != 1 {
		t.Fatalf("MDX preview: focus %v, path %s, headings %v, links %v", m.focus, m.doc.Path, m.doc.Headings, m.doc.Links)
	}
	m.follow(m.doc.Links[0].Target)
	settle(m)
	if filepath.Base(m.doc.Path) != "a.md" {
		t.Fatal("could not follow the Markdown link in the MDX page")
	}
}
