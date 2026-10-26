package main

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"mark/internal/config"
)

func TestTree(t *testing.T) {
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	var names []string
	for _, r := range m.rows {
		names = append(names, r.path)
	}
	if want := "edge-cases guide mermaid reference index.md README.markdown"; strings.Join(names, " ") != want {
		t.Fatalf("collapsed tree = %v", names)
	}
	m.files.selectItem(1) // guide/
	press(m, "enter")
	if !m.rows[1].open || m.rows[2].path != "guide/architecture" {
		t.Fatalf("guide did not open: %v", m.rows[2].path)
	}
	press(m, "h")
	if m.rows[1].open {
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
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", s)
	send(m, tea.WindowSizeMsg{Width: 90, Height: 16})
	press(m, "1")
	m.files.selectItem(0)
	press(m, "enter") // open the first folder: more rows than a page
	start := m.files.cur()
	press(m, "J")
	if m.files.cur() != start+1 {
		t.Fatalf("rebound down: cursor %d, want %d", m.files.cur(), start+1)
	}
	if m.files.count() <= m.files.bl.Paginator.PerPage {
		t.Fatalf("%d rows fit one page of %d: the test needs more", m.files.count(), m.files.bl.Paginator.PerPage)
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
	send(m, tea.MouseMsg{X: fi.x + 2, Y: fi.y + i - m.files.top(), Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}, tea.MouseMsg{X: fi.x + 2, Y: fi.y + i - m.files.top(), Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	if want := filepath.Join("../testdata", filepath.FromSlash(m.rows[i].path)); m.doc.Path != want {
		t.Errorf("click on row %d opened %s, want %s", i, m.doc.Path, want)
	}
}
