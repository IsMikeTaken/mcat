package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"mark/internal/config"
	"mark/internal/doc"
	"mark/internal/theme"
)

// TestNavigation drives the model like a user: ctrl+click a link, go back, use the keyboard link picker, find.
func TestNavigation(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": sample, "other.md": "# Other\n\nhello"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.doc == nil || m.toc.count() != 2 || m.View() == "" {
		t.Fatal("first file not opened")
	}

	l := m.doc.Links[0]
	di := m.docArea()
	send(m, tea.MouseMsg{X: di.x + l.Start, Y: di.y + l.Line - m.top(), Ctrl: true, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if filepath.Base(m.doc.Path) != "other.md" || m.files.cur() != 1 {
		t.Fatalf("ctrl+click opened %s (files cursor %d)", m.doc.Path, m.files.cur())
	}

	send(m, tea.KeyMsg{Type: tea.KeyBackspace})
	if filepath.Base(m.doc.Path) != "a.md" {
		t.Fatalf("back opened %s", m.doc.Path)
	}

	m.focus = docPane
	for _, k := range []string{"]", "]"} {
		send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
	}
	send(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.top() != m.doc.Headings[0].Line || filepath.Base(m.doc.Path) != "a.md" {
		t.Errorf("following #title: top=%d path=%s", m.top(), m.doc.Path)
	}

	send(m, tea.KeyMsg{Type: tea.KeyCtrlF})
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("jump")})
	send(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.finding || len(m.matches) != 1 || !strings.Contains(m.status(), "match 1/1") {
		t.Errorf("find: finding=%v matches=%v status=%q", m.finding, m.matches, m.status())
	}

	if v := m.View(); !strings.Contains(v, "all links") || strings.Count(v, "\n") != 29 {
		t.Errorf("key bar missing or view not 30 rows:\n%s", v)
	}
}

func TestLayoutFillsScreen(t *testing.T) {
	m := newModel("../testdata", discover("../testdata"), "../testdata/guide/architecture/overview.md", config.Defaults())
	for _, size := range [][2]int{{120, 30}, {80, 24}, {60, 20}, {30, 8}} {
		send(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		rows := strings.Split(m.View(), "\n")
		if len(rows) != size[1] {
			t.Errorf("%v: %d rows", size, len(rows))
		}
		for i, r := range rows {
			if w := ansi.StringWidth(r); w > size[0] || (i < len(rows)-1 && w != size[0]) {
				t.Errorf("%v: row %d is %d wide: %q", size, i, w, ansi.Strip(r))
			}
		}
	}
}

func TestDragSelect(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "hello world\n"})
	var copied string
	copyText = func(s string) { copied = s }
	m := newModel("", nil, filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 20})
	s := m.doc.Find("world")[0]
	di := m.docArea()
	y := di.y + s.Line - m.top()
	send(m, tea.MouseMsg{X: di.x + s.Start, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	send(m, tea.MouseMsg{X: di.x + s.End - 1, Y: y, Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft})
	send(m, tea.MouseMsg{X: di.x + s.End - 1, Y: y, Action: tea.MouseActionRelease})
	if copied != "world" || m.msg != "copied 5 characters" {
		t.Errorf("drag select copied %q, status %q", copied, m.msg)
	}
}

// TestDocsSmoke opens every file in testdata/ at several sizes and runs the main actions on it.
func TestDocsSmoke(t *testing.T) {
	copyText = func(string) {}
	files := discover("../testdata")
	if len(files) < 15 {
		t.Fatalf("expected the docs tree, found %d files", len(files))
	}
	for _, f := range files {
		for _, size := range [][2]int{{140, 40}, {90, 30}, {50, 15}} {
			m := newModel("../testdata", files, filepath.Join("../testdata", f), config.Defaults())
			send(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			if m.doc == nil {
				t.Fatalf("%s: not opened (%s)", f, m.msg)
			}
			m.focus = docPane
			for _, k := range []tea.KeyMsg{
				{Type: tea.KeyRunes, Runes: []rune("G")}, {Type: tea.KeyRunes, Runes: []rune("]")}, {Type: tea.KeyRunes, Runes: []rune("[")},
				{Type: tea.KeyCtrlF}, {Type: tea.KeyRunes, Runes: []rune("e")}, {Type: tea.KeyEnter}, {Type: tea.KeyRunes, Runes: []rune("n")},
				{Type: tea.KeyTab}, {Type: tea.KeyRunes, Runes: []rune("j")}, {Type: tea.KeyEnter},
			} {
				send(m, k)
				if rows := strings.Split(m.View(), "\n"); len(rows) != size[1] {
					t.Fatalf("%s at %v after %q: %d rows", f, size, k.String(), len(rows))
				}
			}
		}
	}
}

func TestPaint(t *testing.T) {
	line := "ab\x1b[1mcd\x1b[0mef"
	got := paint(line, []mark{{1, 3, "[", "]"}, {2, 5, "<", ">"}, {5, 6, "{", "}"}})
	// [1,3) owns the shared cell; [2,5) carries on after it; styling inside a highlight is replayed after it
	if want := "a[bc]\x1b[1m<de>\x1b[0m{f}"; got != want {
		t.Errorf("paint = %q, want %q", got, want)
	}
	if ansi.Strip(got) != "a[bc]<de>{f}" {
		t.Errorf("text changed: %q", ansi.Strip(got))
	}
}

func TestSingleFileHidesSidebar(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"only.md": "# Only"})
	for _, m := range []*model{
		newModel("", nil, filepath.Join(dir, "only.md"), config.Defaults()),
		newModel(dir, discover(dir), filepath.Join(dir, "only.md"), config.Defaults()),
	} {
		send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
		if f, _, d := m.layout(); f.w != 0 || d.w != 120 || m.focus != docPane {
			t.Errorf("single file: sidebar %d, doc %d, focus %v", f.w, d.w, m.focus)
		}
	}
}

func TestFooterFollowsFocus(t *testing.T) {
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 140, Height: 30})
	rows := func() (string, string) {
		r := strings.Split(ansi.Strip(m.View()), "\n")
		return r[len(r)-2], r[len(r)-1]
	}
	for _, want := range []struct{ pill, hint string }{{"FILES", "open/toggle"}, {"OUTLINE", "jump"}, {"DOC", "all links"}} {
		status, hint := rows()
		if !strings.HasPrefix(status, " "+want.pill+" ") || !strings.Contains(hint, want.hint) || !strings.Contains(status, "index.md") {
			t.Errorf("focus %v: status %q hint %q", m.focus, status, hint)
		}
		press(m, "tab")
	}
	press(m, "?")
	if v := ansi.Strip(m.View()); !strings.Contains(v, "Keys") || !strings.Contains(v, "close folder") {
		t.Error("help overlay missing")
	}
	press(m, "?")
	if m.showHelp {
		t.Error("? did not close help")
	}
}

func TestThemePicker(t *testing.T) {
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	press(m, "t", "down")
	if !m.picking || m.themeName == "monochrome" || !strings.Contains(ansi.Strip(m.View()), "Theme") {
		t.Fatalf("picker: picking=%v theme=%s", m.picking, m.themeName)
	}
	press(m, "esc")
	if m.picking || m.themeName != "monochrome" {
		t.Errorf("esc should restore monochrome, got %s", m.themeName)
	}
	press(m, "t", "down", "down", "enter")
	if m.picking || m.themeName == "monochrome" || styles.Code != theme.Builtin[m.themeName].Code {
		t.Errorf("enter should keep the previewed theme, got %s", m.themeName)
	}
}

func TestPickerGroups(t *testing.T) {
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if m.groups[0][0] != "monochrome" || m.groups[1][0] != "monochrome" || !slices.Contains(m.groups[1], "harbor-light") ||
		slices.Contains(m.groups[0], "harbor-light") || len(m.groups[2]) != 0 {
		t.Fatalf("groups %v", m.groups)
	}
	press(m, "t", "tab") // dark -> light
	if m.pickGroup != 1 || m.themeName != "monochrome" || !strings.Contains(ansi.Strip(m.View()), "Theme · light") {
		t.Errorf("tab: group %d theme %s", m.pickGroup, m.themeName)
	}
	press(m, "down")
	light := m.themeName
	if theme.Builtin[light].Markdown != "light" {
		t.Errorf("down in light group previewed %s", light)
	}
	press(m, "tab") // -> custom, which is empty: nothing to preview
	if m.pickGroup != 2 || m.themeName != light || !strings.Contains(ansi.Strip(m.View()), "No custom themes yet") {
		t.Errorf("custom: group %d theme %s", m.pickGroup, m.themeName)
	}
	press(m, "down", "h", "h") // down does nothing in an empty group; h twice goes back to dark
	if m.pickGroup != 0 {
		t.Errorf("h: group %d", m.pickGroup)
	}
	press(m, "esc")
	if m.picking || m.themeName != "monochrome" {
		t.Errorf("esc: %s", m.themeName)
	}
}

func TestEmptyFile(t *testing.T) {
	m := newModel("", nil, "../testdata/edge-cases/empty.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 80, Height: 20})
	rows := strings.Split(ansi.Strip(m.View()), "\n")
	mid := rows[m.docArea().y+m.docArea().h/2]
	if i := strings.Index(mid, "This file is empty"); i < 30 || i > 34 {
		t.Errorf("not centred: %q", mid)
	}
}

func TestLinkList(t *testing.T) {
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	press(m, "o")
	if !m.listing || !strings.Contains(ansi.Strip(m.View()), "Links ·") || !strings.HasPrefix(ansi.Strip(m.status()), " LINKS ") {
		t.Fatal("link list not shown")
	}
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "Getting started") || !strings.Contains(v, "guide/getting-started.md") || !regexp.MustCompile(`https://github\.com\s+web`).MatchString(v) {
		t.Errorf("rows should show link text and target:\n%s", v)
	}
	press(m, "down", "enter") // second link: the architecture overview
	if m.listing || !strings.HasSuffix(m.doc.Path, "overview.md") {
		t.Errorf("enter should follow, got %s", m.doc.Path)
	}
	press(m, "o", "esc")
	if m.listing {
		t.Error("esc should close")
	}
	press(m, "]") // ] and [ work from any pane
	if m.link != 0 || m.focus == docPane {
		t.Errorf("] from the files pane: link %d focus %v", m.link, m.focus)
	}
}

func TestClickFollowsLink(t *testing.T) {
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	l, di := m.doc.Links[0], m.docArea()
	at := tea.MouseMsg{X: di.x + l.Start, Y: di.y + l.Line - m.top(), Button: tea.MouseButtonLeft}
	at.Action = tea.MouseActionPress
	send(m, at)
	at.Action = tea.MouseActionRelease
	send(m, at)
	if !strings.HasSuffix(m.doc.Path, "getting-started.md") {
		t.Errorf("click did not follow: %s", m.doc.Path)
	}
}

func TestPaneJumps(t *testing.T) {
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	for k, want := range map[string]pane{"3": docPane, "2": tocPane, "1": filesPane} {
		press(m, k)
		if m.focus != want {
			t.Errorf("%s: focus %v", k, m.focus)
		}
	}
	single := newModel("", nil, "../testdata/index.md", config.Defaults())
	send(single, tea.WindowSizeMsg{Width: 120, Height: 30})
	press(single, "1")
	if single.focus != docPane || !strings.Contains(single.msg, "no sidebar") {
		t.Errorf("single file: focus %v msg %q", single.focus, single.msg)
	}
}

func TestRenderAnyway(t *testing.T) {
	defer func(l int64) { doc.RenderLimit = l }(doc.RenderLimit)
	doc.RenderLimit = 100
	dir := t.TempDir()
	write(t, dir, map[string]string{"big.md": "# Big\n\n" + strings.Repeat("Some *words* here. ", 10), "small.md": "# Small\n"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "big.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if s := ansi.Strip(m.status()); !m.doc.Limited || !strings.Contains(s, "render limit · R renders it") {
		t.Fatalf("status should explain plain text mode: %q", s)
	}
	press(m, "R")
	if m.doc.Limited || m.toc.count() != 1 || !strings.Contains(m.msg, "rendered big.md") {
		t.Fatalf("R did not render: limited=%v toc=%v msg=%q", m.doc.Limited, m.toc.count(), m.msg)
	}
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30}) // the choice survives a re-render
	send(m, cmd())
	if m.doc.Limited {
		t.Error("re-render after resize went back to plain text")
	}
	press(m, "R")
	if m.msg != "already rendered" {
		t.Errorf("R on a rendered file: %q", m.msg)
	}
}

// TestDeferredRender: theme steps and resizes redraw the panes at once and render the document once,
// renderDelay after the last of them; earlier timers are dropped.
func TestDeferredRender(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": sample, "other.md": "# Other\n"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	before := m.doc

	press(m, "t")
	start := time.Now() // before the timer is created
	_, first := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	_, second := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.doc != before || m.themeName == "monochrome" || styles.Code != theme.Builtin[m.themeName].Code {
		t.Fatalf("a theme step should restyle the panes now and leave the document for later")
	}
	m.Update(first()) // superseded by the second step
	if time.Since(start) < renderDelay || m.doc != before {
		t.Fatalf("the first timer should wait renderDelay and then be dropped")
	}
	send(m, second())
	if m.doc == before {
		t.Fatal("the last timer should render the document")
	}

	press(m, "esc")
	send(m, tea.WindowSizeMsg{Width: 60, Height: 20})
	_, resized := m.Update(tea.WindowSizeMsg{Width: 70, Height: 20})
	before = m.doc
	for i, r := range strings.Split(m.View(), "\n") { // old lines are cut to the new width meanwhile
		if w := ansi.StringWidth(r); w > 70 {
			t.Errorf("row %d is %d wide before the render", i, w)
		}
	}
	send(m, resized())
	if m.doc == before || ansi.StringWidth(m.doc.Plain[0]) > m.docArea().w {
		t.Fatalf("resize did not render at the new width")
	}

	_, pending := m.Update(tea.WindowSizeMsg{Width: 90, Height: 20})
	m.follow("other.md") // opening a file renders it, so the pending render is dropped
	settle(m)
	opened := m.doc
	send(m, pending())
	if m.doc != opened {
		t.Error("a render pending from before an open replaced the opened file")
	}
}

// TestCopyWholeWrites writes big frames and OSC 52 copies at once to one file, a pipe, where a large write
// goes out in several pieces: a copy must never land inside a frame (see copyText).
func TestCopyWholeWrites(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	out := w
	frame, seq := strings.Repeat("x", 300<<10), "\x1b]52;c;aGk=\a"
	got := make(chan []byte)
	go func() { b, _ := io.ReadAll(r); got <- b }()
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(2)
		go func() { defer wg.Done(); out.Write([]byte(frame)) }()
		go func() { defer wg.Done(); termenv.NewOutput(out).Copy("hi") }()
	}
	wg.Wait()
	w.Close()
	rest := strings.ReplaceAll(strings.ReplaceAll(string(<-got), frame, ""), seq, "")
	if rest != "" {
		t.Fatalf("frames and copies interleaved: %d stray bytes", len(rest))
	}
}

// TestTableLines: the overlays' bubbles table cuts long cells to their column and selects one row.
func TestTableLines(t *testing.T) {
	l := tableLines([]string{"Line", "Text"}, []int{4, 10}, [][]string{{"1", "a very long cell text"}, {"22", "short"}}, 1)
	if len(l) != 4 {
		t.Fatalf("%d lines, want header, rule and 2 rows: %q", len(l), l)
	}
	if !strings.Contains(ansi.Strip(l[2]), "a very lo…") {
		t.Errorf("long cell not cut: %q", ansi.Strip(l[2]))
	}
	for _, x := range l {
		if ansi.StringWidth(x) > 4+2+10+2 {
			t.Errorf("wider than its columns: %q", ansi.Strip(x))
		}
	}
	if strings.Contains(l[2], "\x1b[") || !strings.Contains(l[3], "\x1b[") {
		t.Errorf("only the row at the cursor should be styled: %q / %q", l[2], l[3])
	}
}

// TestHover: the pointer highlights what it is over (sidebar row, link, overlay row) without a click, and a
// click on an overlay row picks it.
func TestHover(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# A\n\nSee [other](other.md) here.\n", "other.md": "# Other\n"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	move := func(x, y int) { send(m, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionMotion}) }

	da, l := m.docArea(), m.doc.Links[0]
	move(da.x+l.Start+1, da.y+l.Line-m.top())
	if !strings.Contains(m.docRow(l.Line, da.w), hover.On) {
		t.Error("the link under the pointer should be highlighted")
	}
	move(0, 0)
	if strings.Contains(m.docRow(l.Line, da.w), hover.On) || m.fg != nil {
		t.Error("moving away should clear the highlight, and hover never renders")
	}

	f, _, _ := m.layout()
	fi := f.inner()
	move(fi.x+2, fi.y+1) // the second file row
	if rows := m.files.view(fi.h, fi.w, false, m.hoverRow(&m.files, fi)); !strings.Contains(rows[1], hover.On) {
		t.Errorf("the hovered file row should be highlighted: %q", rows[1])
	}

	press(m, "o") // the link list
	_, _, d := m.layout()
	y := max((d.h-(1+4))/2, 0) + 3 // the only row
	if m.overlayRow(1, 0, y) != 0 {
		t.Fatalf("overlay row under y=%d not found", y)
	}
	send(m, tea.MouseMsg{X: 10, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.listing || m.doc.Path != filepath.Join(dir, "other.md") {
		t.Errorf("a click on the overlay row should follow it: listing %v, open %s", m.listing, m.doc.Path)
	}
}

// A config naming a theme that doesn't exist asks, over everything, whether to remove it: n keeps it in
// the file, y takes it out.
func TestMissingThemePrompt(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.yaml")
	write(t, dir, map[string]string{"config.yaml": "theme:\n  name: folio\nlayout:\n  sidebar_width: 30\n"})
	s, _ := config.Load(cfg)
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", s)
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if v := ansi.Strip(m.View()); !strings.Contains(v, "Missing themes") || !strings.Contains(v, "theme.name: folio in "+cfg) {
		t.Fatalf("no question:\n%s", v)
	}
	press(m, "t")
	if m.picking {
		t.Error("the question should take the keys first")
	}
	press(m, "n")
	if b, _ := os.ReadFile(cfg); len(m.orphans) != 0 || strings.Contains(ansi.Strip(m.View()), "Missing themes") || !strings.Contains(string(b), "folio") {
		t.Errorf("n should close the question and keep the file:\n%s", b)
	}
	m.apply(s)
	press(m, "y")
	if b, _ := os.ReadFile(cfg); len(m.orphans) != 0 || strings.Contains(string(b), "folio") || !strings.Contains(string(b), "sidebar_width: 30") {
		t.Errorf("y should remove theme.name and keep the rest:\n%s", b)
	}
}

func TestStressAnchors(t *testing.T) {
	d, err := loadAt("../testdata/edge-cases/stress-long.md", 100, false)
	if err != nil {
		t.Fatal(err)
	}
	m := &model{doc: d, w: 140, h: 40}
	for _, l := range d.Links {
		if strings.HasPrefix(l.Target, "#") {
			m.msg = ""
			m.follow(l.Target)
			if m.msg != "" {
				t.Errorf("%s: %s", l.Target, m.msg)
			}
		}
	}
}
