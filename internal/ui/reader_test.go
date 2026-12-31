package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/config"
)

func openModel(t *testing.T, name, body string) *model {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, map[string]string{name: body})
	m := newModel("", nil, filepath.Join(dir, name), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 60, Height: 14})
	return m
}

func typed(m *model, text string) {
	for _, r := range text {
		press(m, string(r))
	}
	press(m, "enter")
}

func (m *model) screen() string { return strings.Join(m.doc.Plain, "\n") }

// The reader's keys on a data file: source view, go to line, filter, pan and copying a key path.
func TestReaderKeys(t *testing.T) {
	m := openModel(t, "a.json", `{"server":{"port":80,"note":"`+strings.Repeat("x", 100)+`end"},"last":1,"a":[1,2,3,4,5,6,7,8,9,10,11,12]}`)
	if !strings.Contains(m.screen(), `"port": 80`) || m.doc.Wide == 0 {
		t.Fatalf("not laid out as wide JSON:\n%s", m.screen())
	}
	for range 20 {
		press(m, "l")
	}
	if !strings.Contains(m.docRow(4, m.docArea().w), "end") {
		t.Errorf("panning didn't reach the end of the long line: %q", m.docRow(4, m.docArea().w))
	}
	press(m, ":")
	typed(m, "15")
	if m.top() == 0 {
		t.Error("go to line didn't scroll")
	}
	press(m, "&")
	typed(m, "port")
	if len(m.doc.Lines) != 2 {
		t.Errorf("filter kept %d rows, want the label and one line:\n%s", len(m.doc.Lines), m.screen())
	}
	press(m, "esc")
	m.focus = tocPane
	m.toc.selectItem(1)
	press(m, "y")
	if m.msg != "copied server.port" {
		t.Errorf("key path: %q", m.msg)
	}
	m.focus = docPane
	press(m, "s")
	if !strings.Contains(m.screen(), `{"server":{"port":80`) {
		t.Errorf("source view:\n%s", m.screen())
	}
}

func TestOpenOutside(t *testing.T) {
	var opened string
	defer func(f func(string) tea.Cmd) { openFile = f }(openFile)
	openFile = func(p string) tea.Cmd { opened = p; return nil }
	m := openModel(t, "blob", "\x00\x01")
	press(m, "e")
	if filepath.Base(opened) != "blob" {
		t.Errorf("e opened %q", opened)
	}
}

func folderModel(t *testing.T, files map[string]string) (*model, string) {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, files)
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	m.marksFile = filepath.Join(t.TempDir(), "history", "bookmarks.json")
	send(m, tea.WindowSizeMsg{Width: 90, Height: 24})
	return m, dir
}

// run finishes a command the way the runtime would, batches included.
func run(m *model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			run(m, c)
		}
	case filesMsg, listMsg, grepMsg, marksMsg, ConfigSavedMsg, ConfigReloadedMsg:
		_, next := m.Update(msg)
		settle(m)
		run(m, next)
	}
}

// do presses keys, running what they start. Typing commands only blink the cursor, so they are skipped.
func do(m *model, keys ...string) {
	for _, k := range keys {
		_, cmd := m.Update(kp(k))
		settle(m)
		if len(k) > 1 || m.chooser == nil || m.chooser.input == nil {
			run(m, cmd)
		} else if t := m.chooser.typed; t != nil {
			run(m, t())
		}
	}
}

func TestReaderNavigation(t *testing.T) {
	m, dir := folderModel(t, map[string]string{"a.md": "# A\n\n[b](b.md)\n", "sub/b.md": "# B\n\n" + strings.Repeat("filler\n\n", 40) + "needle here\n", "b.md": "# Bee\n"})
	open := func(want string) {
		t.Helper()
		if got, _ := filepath.Rel(dir, m.doc.Path); filepath.ToSlash(got) != want {
			t.Errorf("open file is %s, want %s (msg %q)", got, want, m.msg)
		}
	}
	do(m, "ctrl+p", "s", "u", "b", "enter")
	open("sub/b.md")
	do(m, "m", "backspace")
	open("a.md")
	do(m, "ctrl+]")
	open("sub/b.md")
	do(m, "backspace", "M", "enter")
	open("sub/b.md")
	do(m, "backspace", "ctrl+s", "n", "e", "e", "d", "enter")
	do(m, "enter")
	open("sub/b.md")
	if m.top() == 0 || !strings.Contains(m.screen(), "needle") || m.find.Value() != "need" {
		t.Errorf("search hit not shown: top %d, find %q", m.top(), m.find.Value())
	}
	do(m, "backspace")
	if m.chooser != m.lastSearch || m.chooser == nil {
		t.Fatal("backspace didn't return to the results")
	}
	do(m, "esc", "ctrl+o", "s", "u", "b", "enter", "enter")
	open("sub/b.md")
}

func TestRenderCommand(t *testing.T) {
	a, err := parseArgs([]string{"render", "--width", "40", "--plain", "-"})
	if err != nil || !a.render || a.width != 40 || a.path != "-" {
		t.Fatalf("%+v %v", a, err)
	}
	path, remove, err := spool(strings.NewReader("diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	var out strings.Builder
	if err := renderTo(&out, cliArgs{path: path, render: true, width: 40}, config.Defaults()); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); filepath.Ext(path) != ".diff" || !strings.Contains(got, "+b") || strings.Contains(got, "\x1b") {
		t.Errorf("piped diff printed as (%s):\n%s", path, got)
	}
}

func TestFocusBlock(t *testing.T) {
	m := openModel(t, "a.md", "# T\n\n| name | note |\n| --- | --- |\n| a | "+strings.Repeat("long ", 30)+"end |\n\n```go\nx := 1\n```\n")
	press(m, "z")
	if m.zoomed == nil || m.doc.Wide == 0 || !strings.Contains(m.screen(), "end") {
		t.Fatalf("table not focused at full width (%q):\n%s", m.msg, m.screen())
	}
	press(m, "esc")
	if m.zoomed != nil || !strings.Contains(m.screen(), "x := 1") {
		t.Error("esc didn't return to the document")
	}
}

func TestSidebarLayout(t *testing.T) {
	m, _ := folderModel(t, map[string]string{"a.md": "# A\n", "b.md": "# B\n"})
	width := func() int { return m.side().w }
	before := width()
	press(m, ">")
	if width() <= before {
		t.Errorf("sidebar didn't widen: %d then %d", before, width())
	}
	press(m, "ctrl+b")
	if width() != 0 || m.docArea().w <= 60 {
		t.Errorf("sidebar not hidden: %d wide, document %d", width(), m.docArea().w)
	}
	press(m, "2")
	if width() == 0 || m.focus != tocPane {
		t.Error("asking for a pane didn't bring the sidebar back")
	}
	send(m, tea.WindowSizeMsg{Width: 60, Height: 24})
	if width() != 0 {
		t.Fatal("narrow terminal shows a sidebar unasked")
	}
	press(m, "1")
	if width() == 0 {
		t.Fatal("no drawer")
	}
	press(m, "down", "enter")
	if width() != 0 || filepath.Base(m.doc.Path) != "b.md" {
		t.Errorf("opening from the drawer: width %d, file %s", width(), m.doc.Path)
	}
	s := config.Defaults()
	s.Sidebar = "tabs"
	m.apply(s)
	send(m, tea.WindowSizeMsg{Width: 90, Height: 24})
	press(m, "2")
	if f, c, d := m.layout(); f.w != 0 || c.h != d.h {
		t.Errorf("tabs: files %+v contents %+v", f, c)
	}
	s.Sidebar = "right"
	m.apply(s)
	if m.side().x <= m.docArea().x || !strings.Contains(m.view(), "files · 2") {
		t.Errorf("right sidebar at %d, document at %d", m.side().x, m.docArea().x)
	}
}

func TestFileSettings(t *testing.T) {
	t.Setenv("MCAT_CONFIG", filepath.Join(t.TempDir(), "config.yaml"))
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, dir, map[string]string{"a.dat": "x;y\n1;2\n", ".mcat.yaml": "# mine\nfiles:\n  # keep\n  - match: \"*.md\"\n    view: source\n"})
	m := newModel("", nil, filepath.Join(dir, "a.dat"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 90, Height: 24})
	press(m, "S")
	press(m, "down", "down", "down")
	for m.viewOf(m.doc.Path).As != "csv" {
		press(m, "l")
	}
	if !strings.Contains(m.screen(), "x │ y") {
		t.Errorf("read as csv:\n%s", m.screen())
	}
	press(m, "down", "down", "down")
	do(m, "enter")
	saved, _ := os.ReadFile(filepath.Join(dir, ".mcat.yaml"))
	for _, want := range []string{"# mine", "# keep", "a.dat", "as: csv", "view: source"} {
		if !strings.Contains(string(saved), want) {
			t.Errorf("no %q in the saved config:\n%s", want, saved)
		}
	}
	s, warnings := config.Load(config.Files()...)
	if len(warnings) != 0 || len(s.Rules) != 2 || !s.Rules[1].Matches(m.doc.Path) {
		t.Errorf("rules %+v warnings %q", s.Rules, warnings)
	}
}
