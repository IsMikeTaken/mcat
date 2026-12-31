package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/doc"
	"github.com/IsMikeTaken/mcat/internal/theme"
)

// TestNavigation drives the model like a user: ctrl+click a link, go back, use the keyboard link picker, find.
func TestNavigation(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": sample, "other.md": "# Other\n\nhello"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.doc == nil || m.toc.count() != 2 || m.view() == "" {
		t.Fatal("first file not opened")
	}

	l := m.doc.Links[0]
	di := m.docArea()
	send(m, tea.MouseClickMsg{X: di.x + l.Start, Y: di.y + l.Line - m.top(), Button: tea.MouseLeft, Mod: tea.ModCtrl})
	if filepath.Base(m.doc.Path) != "other.md" || m.files.cur() != 1 {
		t.Fatalf("ctrl+click opened %s (files cursor %d)", m.doc.Path, m.files.cur())
	}

	send(m, kp("backspace"))
	if filepath.Base(m.doc.Path) != "a.md" {
		t.Fatalf("back opened %s", m.doc.Path)
	}

	m.focus = docPane
	for _, k := range []string{"]", "]"} {
		send(m, kp(k))
	}
	send(m, kp("enter"))
	if m.top() != m.doc.Headings[0].Line || filepath.Base(m.doc.Path) != "a.md" {
		t.Errorf("following #title: top=%d path=%s", m.top(), m.doc.Path)
	}

	send(m, kp("ctrl+f"))
	send(m, kp("jump"))
	send(m, kp("enter"))
	if m.finding || m.matches.Count() != 1 || !strings.Contains(ansi.Strip(m.status()), "1/1 matches") {
		t.Errorf("find: finding=%v matches=%v status=%q", m.finding, m.matches, m.status())
	}

	if v := m.view(); !strings.Contains(v, "all links") || strings.Count(v, "\n") != 29 {
		t.Errorf("key bar missing or view not 30 rows:\n%s", v)
	}
}

func TestFindAcceptsTerminalPaste(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	press(m, "ctrl+f")
	send(m, tea.PasteMsg{Content: "guide"})
	if m.find.Value() != "guide" || m.matches.Count() == 0 {
		t.Fatalf("pasted query %q found %d matches", m.find.Value(), m.matches.Count())
	}
}

func TestLayoutFillsScreen(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/guide/architecture/overview.md", config.Defaults())
	for _, size := range [][2]int{{120, 30}, {80, 24}, {60, 20}, {30, 8}} {
		send(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		rows := strings.Split(m.view(), "\n")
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
	copyText = func(s string) tea.Cmd { copied = s; return nil }
	m := newModel("", nil, filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 20})
	line := slices.IndexFunc(m.doc.Plain, func(row string) bool { return strings.Contains(row, "world") })
	if line < 0 {
		t.Fatal("fixture did not render world")
	}
	di := m.docArea()
	y := di.y + line - m.top()
	x := di.x + strings.Index(m.doc.Plain[line], "world")
	send(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	send(m, tea.MouseMotionMsg{X: x + 4, Y: y, Button: tea.MouseLeft})
	send(m, tea.MouseReleaseMsg{X: x + 4, Y: y, Button: tea.MouseLeft})
	if copied != "world" || m.msg != "copied 5 characters" {
		t.Errorf("drag select copied %q, status %q", copied, m.msg)
	}
}

// TestDocsSmoke opens every file in testdata/ at several sizes and runs the main actions on it.
func TestDocsSmoke(t *testing.T) {
	copyText = func(string) tea.Cmd { return nil }
	files := discover("testdata")
	if len(files) < 15 {
		t.Fatalf("expected the docs tree, found %d files", len(files))
	}
	for _, f := range files {
		for _, size := range [][2]int{{140, 40}, {90, 30}, {50, 15}} {
			m := newModel("testdata", files, filepath.Join("testdata", f), config.Defaults())
			send(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			if m.doc == nil {
				t.Fatalf("%s: not opened (%s)", f, m.msg)
			}
			m.focus = docPane
			for _, k := range []tea.KeyPressMsg{
				kp("G"), kp("]"), kp("["),
				kp("ctrl+f"), kp("e"), kp("enter"), kp("n"),
				kp("tab"), kp("j"), kp("enter"),
			} {
				send(m, k)
				if rows := strings.Split(m.view(), "\n"); len(rows) != size[1] {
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
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 140, Height: 30})
	rows := func() (string, string) {
		r := strings.Split(ansi.Strip(m.view()), "\n")
		return r[len(r)-2], r[len(r)-1]
	}
	for _, want := range []struct{ pill, hint string }{{"FILES", "open/toggle"}, {"OUTLINE", "jump"}, {"DOC", "all links"}} {
		status, hint := rows()
		if !strings.HasPrefix(status, " "+want.pill+" ") || !strings.Contains(hint, want.hint) || !strings.Contains(status, "§ Project Docs") {
			t.Errorf("focus %v: status %q hint %q", m.focus, status, hint)
		}
		// the file's path heads the document, and the focused section is marked
		v := ansi.Strip(m.view())
		marked := strings.Count(v, "▌files") + strings.Count(v, "▌contents") + strings.Count(v, "▌index.md")
		if top, _, _ := strings.Cut(v, "\n"); !strings.Contains(top, "index.md") || marked != 1 {
			t.Errorf("focus %v: top row %q, %d focus markers", m.focus, top, marked)
		}
		press(m, "tab")
	}
	press(m, "?")
	if v := ansi.Strip(m.view()); !strings.Contains(v, "Keys") || !strings.Contains(v, "close folder") {
		t.Error("help overlay missing")
	}
	press(m, "?")
	if m.showHelp {
		t.Error("? did not close help")
	}
}

func TestThemePicker(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	start := m.themeName
	press(m, "t", "down")
	if !m.picking || m.themeName == start || !strings.Contains(ansi.Strip(m.view()), "Theme") {
		t.Fatalf("picker: picking=%v theme=%s", m.picking, m.themeName)
	}
	press(m, "esc")
	if m.picking || m.themeName != start {
		t.Errorf("esc should restore %s, got %s", start, m.themeName)
	}
	press(m, "t", "down", "down", "enter")
	if m.picking || m.themeName == start || styles.Syntax.Name != theme.Builtin[m.themeName].Syntax().Name {
		t.Errorf("enter should keep the previewed theme, got %s", m.themeName)
	}
}

func TestPickerGroups(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if m.groups[0][0] != "monochrome" || m.groups[1][0] != "monochrome" || !slices.Contains(m.groups[1], "harbor-light") ||
		slices.Contains(m.groups[0], "harbor-light") || len(m.groups[2]) != 0 {
		t.Fatalf("groups %v", m.groups)
	}
	press(m, "t", "tab") // dark -> light
	if m.pickGroup != 1 || m.themeName != "monochrome" || !strings.Contains(ansi.Strip(m.view()), "Theme · light") {
		t.Errorf("tab: group %d theme %s", m.pickGroup, m.themeName)
	}
	press(m, "down")
	light := m.themeName
	if !theme.Builtin[light].IsLight() {
		t.Errorf("down in light group previewed %s", light)
	}
	press(m, "tab") // -> custom, which is empty: nothing to preview
	if m.pickGroup != 2 || m.themeName != light || !strings.Contains(ansi.Strip(m.view()), "No custom themes yet") {
		t.Errorf("custom: group %d theme %s", m.pickGroup, m.themeName)
	}
	press(m, "down", "h", "h") // down does nothing in an empty group; h twice goes back to dark
	if m.pickGroup != 0 {
		t.Errorf("h: group %d", m.pickGroup)
	}
	press(m, "esc")
	if m.picking || m.themeName != "ember" {
		t.Errorf("esc: %s", m.themeName)
	}
}

func TestEmptyFile(t *testing.T) {
	m := newModel("", nil, "testdata/edge-cases/empty.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 80, Height: 20})
	rows := strings.Split(ansi.Strip(m.view()), "\n")
	mid := rows[m.docArea().y+m.docArea().h/2]
	if i := strings.Index(mid, "This file is empty"); i < 30 || i > 34 {
		t.Errorf("not centred: %q", mid)
	}
}

func TestLinkList(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	press(m, "o")
	if !m.listing || !strings.Contains(ansi.Strip(m.view()), "Links ·") || !strings.HasPrefix(ansi.Strip(m.status()), " LINKS ") {
		t.Fatal("link list not shown")
	}
	v := ansi.Strip(m.view())
	if !strings.Contains(v, "Getting started") || !strings.Contains(v, "guide/getting-started.md") || !regexp.MustCompile(`web\s+https://github\.com`).MatchString(v) {
		t.Errorf("rows should show link text and target:\n%s", v)
	}
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	compact := ansi.Strip(m.linksBox())
	if strings.Contains(compact, "Kind") || !strings.Contains(compact, "guide/getting-started.md") {
		t.Fatalf("compact link picker should prioritize the destination:\n%s", compact)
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
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	l, di := m.doc.Links[0], m.docArea()
	send(m, tea.MouseClickMsg{X: di.x + l.Start, Y: di.y + l.Line - m.top(), Button: tea.MouseLeft})
	send(m, tea.MouseReleaseMsg{X: di.x + l.Start, Y: di.y + l.Line - m.top(), Button: tea.MouseLeft})
	if !strings.HasSuffix(m.doc.Path, "getting-started.md") {
		t.Errorf("click did not follow: %s", m.doc.Path)
	}
}

func TestPaneJumps(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	for k, want := range map[string]pane{"3": docPane, "2": tocPane, "1": filesPane} {
		press(m, k)
		if m.focus != want {
			t.Errorf("%s: focus %v", k, m.focus)
		}
	}
	single := newModel("", nil, "testdata/index.md", config.Defaults())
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
	fast := tick // this one checks the wait, so it uses the real timer
	tick = tea.Tick
	defer func() { tick = fast }()
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": sample, "other.md": "# Other\n"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	before := m.doc

	press(m, "t")
	start := time.Now() // before the timer is created
	_, first := m.Update(kp("down"))
	_, second := m.Update(kp("down"))
	if m.doc != before || m.themeName == "monochrome" || styles.Syntax.Name != theme.Builtin[m.themeName].Syntax().Name {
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
	for i, r := range strings.Split(m.view(), "\n") { // old lines are cut to the new width meanwhile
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

// Space pages down, as in v1, though Bubble Tea v2 names the key "space" and config files write " ".
func TestSpacePagesDown(t *testing.T) {
	m := newModel("", nil, "testdata/edge-cases/stress-long.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	send(m, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if m.top() != m.viewH() {
		t.Errorf("space: top %d, want %d", m.top(), m.viewH())
	}
	s, _ := loadConfigFrom(t, "keys:\n  page_down: [\" \", x]\n")
	m = newModel("", nil, "testdata/edge-cases/stress-long.md", s)
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30}, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if m.top() != m.viewH() {
		t.Errorf("space from the config: top %d", m.top())
	}
}

func loadConfigFrom(t *testing.T, yaml string) (config.Settings, []string) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"c.yaml": yaml})
	return config.Load(filepath.Join(dir, "c.yaml"))
}

// On a wide terminal the document keeps to max_width, centred in its pane; 0 lifts the limit.
func TestReadingWidth(t *testing.T) {
	m := newModel("", nil, "testdata/guide/getting-started.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 200, Height: 30})
	a := m.docArea()
	if a.w != 88 || a.x != (200-88)/2 {
		t.Errorf("capped area %+v", a)
	}
	for _, l := range m.doc.Plain {
		if ansi.StringWidth(l) > 88 {
			t.Fatalf("a line wider than the cap: %q", l)
		}
	}
	for _, c := range []struct {
		yaml string
		want int
		warn bool
	}{{"layout:\n  max_width: 0\n", 0, false}, {"layout:\n  max_width: 120\n", 120, false}, {"layout:\n  max_width: 20\n", 88, true}} {
		s, w := loadConfigFrom(t, c.yaml)
		if s.MaxWidth != c.want || (len(w) > 0) != c.warn {
			t.Errorf("%q: maxWidth %d, warnings %v", c.yaml, s.MaxWidth, w)
		}
	}
	s, _ := loadConfigFrom(t, "layout:\n  max_width: 0\n")
	m = newModel("", nil, "testdata/guide/getting-started.md", s)
	send(m, tea.WindowSizeMsg{Width: 200, Height: 30})
	if a := m.docArea(); a.w != 200-2*m.docPad() {
		t.Errorf("no limit: area %+v", a)
	}
}

// Below the minimum size mcat says what it needs instead of drawing a squeezed screen.
func TestTooSmall(t *testing.T) {
	m := newModel("", nil, "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 30, Height: 8})
	v := ansi.Strip(m.view())
	rows := strings.Split(v, "\n")
	if !strings.Contains(v, "needs a bigger terminal") || len(rows) != 8 || ansi.StringWidth(rows[0]) != 30 {
		t.Errorf("too small:\n%s", v)
	}
	if _, cmd := m.Update(kp("q")); cmd == nil {
		t.Error("q should still quit")
	}
}

// The sidebar widens with the terminal, the document never gets narrower than minDocW, and the
// files and contents always share the sidebar's height.
func TestBreakpoints(t *testing.T) {
	for _, c := range []struct{ w, side, pad int }{{70, 0, 1}, {100, 24, 2}, {140, 28, 3}, {180, 32, 3}} {
		m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
		send(m, tea.WindowSizeMsg{Width: c.w, Height: 30})
		f, toc, d := m.layout()
		if side := d.x; (c.side == 0 && side != 0) || (c.side > 0 && side < c.side) || d.w < minDocW || d.pad != c.pad {
			t.Errorf("width %d: sidebar %d (want ≥%d), document %d, pad %d (want %d)", c.w, side, c.side, d.w, d.pad, c.pad)
		}
		if c.side > 0 && (f.h < 4 || toc.h < 4 || f.h+toc.h != d.h) {
			t.Errorf("width %d: files %d + contents %d rows, body %d", c.w, f.h, toc.h, d.h)
		}
		if rows := strings.Split(m.view(), "\n"); len(rows) != 30 {
			t.Errorf("width %d: %d rows", c.w, len(rows))
		}
	}
}

// headed is a long document with a heading per section, so jumps scroll.
func headed() string {
	var b strings.Builder
	for _, h := range []string{"# Guide", "## Install", "## Setup notes", "### Quick setup", "## Usage", "## Reset"} {
		b.WriteString(h + "\n\n" + strings.Repeat("Some filler text that runs on.\n\n", 12))
	}
	return b.String()
}

// TestHeadingJump: # works for a single file (no sidebar), starts on the heading being read, filters by
// substring with prefix hits first, and enter scrolls there.
func TestHeadingJump(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": headed()})
	m := newModel("", nil, filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 60, Height: 20})
	if f, _, _ := m.layout(); f.w != 0 {
		t.Fatal("a single file should have no sidebar")
	}
	m.scrollTo(m.doc.Headings[2].Line + 1)
	press(m, "#")
	if !m.jumping || m.jumpCur != 2 || len(m.jumpHits) != 6 || !strings.HasPrefix(ansi.Strip(m.status()), " HEADINGS ") {
		t.Fatalf("# should open on the heading being read: jumping %v cur %d hits %v", m.jumping, m.jumpCur, m.jumpHits)
	}
	if v := ansi.Strip(m.view()); !strings.Contains(v, "Headings ·") || !strings.Contains(v, "Quick setup") {
		t.Errorf("heading list not drawn:\n%s", v)
	}
	press(m, "s", "e", "t")
	want := []string{"Setup notes", "Quick setup", "Reset"} // prefix first, then substrings in document order
	var got []string
	for _, i := range m.jumpHits {
		got = append(got, m.doc.Headings[i].Title)
	}
	if !slices.Equal(got, want) || m.jumpCur != 0 {
		t.Fatalf("filter set: %v cur %d, want %v cur 0", got, m.jumpCur, want)
	}
	press(m, "down", "enter")
	if m.jumping || m.top() != m.doc.Headings[3].Line || m.toc.mark != 3 {
		t.Errorf("enter should jump to Quick setup: jumping %v top %d mark %d", m.jumping, m.top(), m.toc.mark)
	}
	press(m, "#", "z", "z", "z", "enter") // no hits: enter just closes
	if m.jumping || m.top() != m.doc.Headings[3].Line {
		t.Error("enter with no hits should close and stay put")
	}
	press(m, "#", "esc")
	if m.jumping {
		t.Error("esc should close")
	}
}

// TestHeadingStep: } and { move between headings, keep the contents mark in step, and stop at the ends.
func TestHeadingStep(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": headed(), "b.md": "# B"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	hs := m.doc.Headings
	press(m, "{")
	if m.top() != 0 || m.msg != "no previous heading" {
		t.Errorf("{ at the top: top %d msg %q", m.top(), m.msg)
	}
	press(m, "}", "}")
	if m.top() != hs[2].Line || m.toc.mark != 2 {
		t.Errorf("}} should reach the third heading: top %d mark %d", m.top(), m.toc.mark)
	}
	m.scrollTo(hs[2].Line + 3)
	press(m, "{")
	if m.top() != hs[2].Line {
		t.Errorf("{ inside a section goes to its heading, top %d", m.top())
	}
	for range hs {
		press(m, "}")
	}
	if m.msg != "no next heading" {
		t.Errorf("} past the last heading: msg %q", m.msg)
	}
	m.scrollTo(0) // outside Update: View must only read the mark, not move it
	before := m.toc.mark
	m.view()
	if m.toc.mark != before {
		t.Error("view changed the contents mark")
	}
}

func TestLiveReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.md")
	body := "# Top\n\n" + strings.Repeat("line\n\n", 60)
	write(t, dir, map[string]string{"a.md": body})
	m := newModel("", nil, path, config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 60, Height: 20})
	m.scrollTo(10)
	d := m.doc
	if m.Update(watchMsg{}); m.fg != nil || m.doc != d {
		t.Fatal("an unchanged file should start no render")
	}
	write(t, dir, map[string]string{"a.md": body + "Appended\n"})
	send(m, watchMsg{})
	if m.doc == d || !strings.Contains(strings.Join(m.doc.Plain, "\n"), "Appended") || m.top() != 10 {
		t.Fatalf("changed file not reloaded in place: top %d", m.top())
	}
	d = m.doc
	os.Remove(path)
	send(m, watchMsg{})
	if m.doc != d || !strings.Contains(ansi.Strip(m.msg), "gone") {
		t.Fatalf("deleted file: doc kept %v, msg %q", m.doc == d, m.msg)
	}
	write(t, dir, map[string]string{"a.md": "# Back\n"})
	send(m, tea.FocusMsg{}) // focus checks at once, without waiting for the tick
	if !strings.Contains(strings.Join(m.doc.Plain, "\n"), "Back") {
		t.Fatal("a file written back should reload on focus")
	}
	write(t, dir, map[string]string{"a.md": "# Back\n\x00"}) // now its render fails
	send(m, watchMsg{})
	if !strings.Contains(m.msg, "binary") {
		t.Fatalf("failed reload: msg %q", m.msg)
	}
	if m.Update(watchMsg{}); m.fg != nil {
		t.Error("a failed reload is tried again on every tick")
	}
}

func TestCopyBlock(t *testing.T) {
	var got []string
	old := copyText
	copyText = func(s string) tea.Cmd { got = append(got, s); return nil }
	t.Cleanup(func() { copyText = old })
	dir := t.TempDir()
	path := filepath.Join(dir, "a.md")
	write(t, dir, map[string]string{"a.md": "# Code\n\nIntro.\n\n```go\nfunc f() {\n\treturn\n}\n```\n\n" + strings.Repeat("more\n\n", 40)})
	want := "func f() {\n\treturn\n}\n"

	m := newModel("", nil, path, config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 60, Height: 20})
	press(m, "y")
	b, da := m.doc.Blocks[0], m.docArea()
	if len(got) != 1 || got[0] != want || m.flash == nil {
		t.Fatalf("y copied %q, flash %v", got, m.flash)
	}
	if top, side := ansi.Strip(m.docRow(b.From-1, da.w)), ansi.Strip(m.docRow(b.From+1, da.w)); !strings.HasPrefix(strings.TrimSpace(top), "╭─") ||
		!strings.HasSuffix(strings.TrimRight(top, " "), "╮") || []rune(side)[b.Col] != '│' {
		t.Errorf("no frame around the copied block:\n%s\n%s", top, side)
	}
	if v := ansi.Strip(m.view()); !strings.Contains(v, "go block · 3 lines") {
		t.Errorf("no popup:\n%s", v)
	}
	m.Update(flashMsg{m.flashGen})
	if m.flash != nil || strings.Contains(ansi.Strip(m.view()), "go block · 3 lines") {
		t.Error("the flash should end with its flashMsg")
	}

	y := da.y + b.From - m.top() // a click on the label row copies too
	send(m, tea.MouseClickMsg{X: da.x + b.Col + 3, Y: y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: da.x + b.Col + 3, Y: y, Button: tea.MouseLeft})
	if len(got) != 2 || got[1] != want || m.flash == nil {
		t.Fatalf("label click copied %q", got)
	}
	m.scrollTo(len(m.doc.Lines))
	press(m, "y")
	if len(got) != 2 || m.msg != "no code block on screen" || m.flash != nil {
		t.Errorf("no block on screen: copied %q, msg %q", got, m.msg)
	}

	s := config.Defaults() // popup off, key rebound
	s.CopyPopup = false
	if w := s.Keys.Rebind(map[string][]string{"copy_block": {"Y"}}); len(w) > 0 {
		t.Fatal(w)
	}
	m = newModel("", nil, path, s)
	send(m, tea.WindowSizeMsg{Width: 60, Height: 20})
	press(m, "y")
	if len(got) != 2 {
		t.Fatal("y should no longer copy once rebound")
	}
	press(m, "Y")
	if len(got) != 3 || !strings.Contains(m.msg, "copied go block, 3 lines") || strings.Contains(ansi.Strip(m.view()), "go block · 3") {
		t.Errorf("popup off: msg %q", m.msg)
	}
	if h := ansi.Strip(strings.Join(m.helpLines(200), "\n")); !strings.Contains(h, "CODE BLOCKS") || !strings.Contains(h, "copy the code block on screen") {
		t.Errorf("help has no code blocks section:\n%s", h)
	}
}

func TestWidthToggle(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": headed()})
	m := newModel("", nil, filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 200, Height: 30})
	if m.docArea().w != m.maxW {
		t.Fatalf("reading width %d, want %d", m.docArea().w, m.maxW)
	}
	press(m, "w")
	send(m, renderMsg{m.gen})
	if w := m.docArea().w; w <= m.maxW || m.shown.width != w-1 || m.msg != "full width" {
		t.Fatalf("w: area %d, rendered for %d, msg %q", w, m.shown.width, m.msg)
	}
	press(m, "w")
	send(m, renderMsg{m.gen})
	if m.docArea().w != m.maxW || m.shown.width != m.maxW-1 {
		t.Fatalf("second w: area %d, rendered for %d", m.docArea().w, m.shown.width)
	}
}

func TestBlurFade(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": headed()})
	m := newModel("", nil, filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	focused := m.view()
	send(m, tea.BlurMsg{})
	blurred := m.view()
	if blurred == focused || ansi.Strip(blurred) != ansi.Strip(focused) || m.fg != nil {
		t.Fatal("blur should change the focus marker's colour only, without a render")
	}
	send(m, tea.FocusMsg{})
	if m.view() != focused {
		t.Error("focus should bring the marker back")
	}
}

func TestKeepPlace(t *testing.T) {
	dir := t.TempDir()
	body := "# A\n\n" + strings.Repeat("a\n\n", 30) + "## B\n\n" + strings.Repeat("b\n\n", 30)
	write(t, dir, map[string]string{"a.md": body})
	m := newModel("", nil, filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 60, Height: 20})
	m.scrollTo(m.doc.Headings[1].Line + 3)
	write(t, dir, map[string]string{"a.md": "intro\n\n" + strings.Repeat("new\n\n", 10) + body})
	send(m, watchMsg{})
	if want := m.doc.Headings[1].Line + 3; m.top() != want {
		t.Fatalf("lines added above: top %d, want %d (3 below B)", m.top(), want)
	}
}

func TestCodeFind(t *testing.T) {
	var got []string
	old := copyText
	copyText = func(s string) tea.Cmd { got = append(got, s); return nil }
	t.Cleanup(func() { copyText = old })
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# Code\n\n```go\nfunc f() {}\n```\n\ntext\n\n```bash\necho (hi)\n```\n\nmore\n\n```python\nprint(1)\n```\n" + strings.Repeat("\nend\n", 30)})
	m := newModel("", nil, filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 70, Height: 20})
	find := func(q string) int {
		m.find.SetValue(q)
		m.search()
		settle(m)
		if !m.codeFind {
			t.Fatalf("%q is not a code find", q)
		}
		return m.matches.Count()
	}
	for q, want := range map[string]int{"c:": 3, "code:go|PY": 2, "c:echo": 1, "C:(": 3, "c:(hi": 1, "c:nothing": 0} {
		if n := find(q); n != want {
			t.Errorf("find %q: %d blocks, want %d", q, n, want)
		}
	}
	find("c:")
	press(m, "n")
	b := m.doc.Blocks[1]
	if m.matches.Line(m.match) != b.From {
		t.Fatalf("n should step to the second block's label row")
	}
	press(m, "y")
	if len(got) != 1 || got[0] != "echo (hi)\n" {
		t.Fatalf("y after a code find copied %q", got)
	}
	if row := m.docRow(b.From+1, m.docArea().w); !strings.Contains(row, styles.Doc.Selection.On) {
		t.Error("the copied block should be highlighted whole")
	}
	m.find.SetValue("echo")
	m.search()
	settle(m)
	if m.codeFind || m.matches.Count() != 1 {
		t.Errorf("a plain find: code %v, %d matches", m.codeFind, m.matches.Count())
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

// TestHover: the pointer highlights what it is over (sidebar row, link, code label, overlay row) without a
// click, and a click on an overlay row picks it.
func TestHover(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# A\n\nSee [other](other.md) here.\n\n```go\nx := 1\n```\n", "other.md": "# Other\n"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if v := m.View(); v.MouseMode != tea.MouseModeAllMotion {
		t.Fatal("hover needs all-motion mouse reporting")
	}
	move := func(x, y int) { send(m, tea.MouseMotionMsg{X: x, Y: y}) }

	da, l := m.docArea(), m.doc.Links[0]
	move(da.x+l.Start+1, da.y+l.Line-m.top())
	if !strings.Contains(m.docRow(l.Line, da.w), underline.On) {
		t.Error("the link under the pointer should be underlined")
	}
	b := m.doc.Blocks[0]
	move(da.x+b.Col+2, da.y+b.From-m.top())
	if !strings.Contains(ansi.Strip(m.docRow(b.From, da.w)), "click to copy") || strings.Contains(m.docRow(l.Line, da.w), underline.On) {
		t.Error("the code label should offer the click, and the link lose its underline")
	}
	if m.fg != nil || m.doc.Path != filepath.Join(dir, "a.md") {
		t.Error("hover must not open or render anything")
	}

	f, _, _ := m.layout()
	fi := f.inner()
	move(fi.x+2, fi.y+1) // the second file row
	rows := m.section("files", &m.files, f, false)
	if !strings.Contains(rows[2], styles.List.CursorBlur.On) {
		t.Errorf("the hovered file row should be highlighted: %q", rows[2])
	}

	press(m, "o") // the link list
	bounds := m.panelBounds(1)
	y := bounds.y + 4
	send(m, tea.MouseClickMsg{X: bounds.x - 1, Y: y, Button: tea.MouseLeft})
	if !m.listing {
		t.Fatal("outside click activated a link")
	}
	move(bounds.x+4, y)
	if m.overlayRow(1, 0, bounds.x+4, y) != 0 {
		t.Fatal("first link missed")
	}
	send(m, tea.MouseClickMsg{X: bounds.x + 4, Y: y, Button: tea.MouseLeft})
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
	m := newModel("testdata", discover("testdata"), "testdata/index.md", s)
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if v := ansi.Strip(m.view()); !strings.Contains(v, "Missing themes") || !strings.Contains(v, "theme.name: folio") {
		t.Fatalf("no question:\n%s", v)
	}
	press(m, "t")
	if m.picking {
		t.Error("the question should take the keys first")
	}
	press(m, "n")
	if b, _ := os.ReadFile(cfg); len(m.orphans) != 0 || strings.Contains(ansi.Strip(m.view()), "Missing themes") || !strings.Contains(string(b), "folio") {
		t.Errorf("n should close the question and keep the file:\n%s", b)
	}
	m.apply(s)
	press(m, "y")
	if b, _ := os.ReadFile(cfg); len(m.orphans) != 0 || strings.Contains(string(b), "folio") || !strings.Contains(string(b), "sidebar_width: 30") {
		t.Errorf("y should remove theme.name and keep the rest:\n%s", b)
	}
}

func TestStressAnchors(t *testing.T) {
	d, err := loadAt("testdata/edge-cases/stress-long.md", 100, false)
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

func TestFindWaitsForBackgroundResults(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# Résumé\n\nTwo entries appear here.\n"})
	m := newModel("", nil, filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 80, Height: 20})
	press(m, "/")
	_, work := m.Update(kp("e"))
	if work == nil || m.matches.Count() != 0 {
		t.Fatal("typing applied the search on the UI loop")
	}
	if status := ansi.Strip(m.status()); !strings.Contains(status, "searching") || strings.Contains(status, "no matches") {
		t.Fatalf("pending search status: %s", status)
	}
}

func TestFindIgnoresResultsFromOldQueriesAndDocuments(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# Résumé\n\nOld prose.\n", "b.md": "# Other\n\nOther prose.\n"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 80, Height: 20})
	press(m, "/")
	m.Update(kp("rés"))
	old := m.findJob.run()
	m.Update(kp("u"))
	m.Update(old)
	if m.matches.Count() != 0 {
		t.Fatal("the old query applied highlights while the newer query was pending")
	}
	m.Update(m.findJob.run())
	if m.matches.Count() != 1 {
		t.Fatalf("the Unicode query found %d matches, want 1", m.matches.Count())
	}
	m.find.SetValue("old")
	m.search()
	old = m.findJob.run()
	m.open(filepath.Join(dir, "b.md"), how{})
	settle(m)
	m.Update(old)
	if m.matches.Count() != 0 {
		t.Fatal("the previous document's search applied to the new document")
	}
}

func TestHeadingJumpReachesWrappedHeading(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "wrapped.md")
	write(t, dir, map[string]string{"wrapped.md": "# First\n\n" +
		strings.Repeat("Intro text.\n\n", 16) +
		"## Wrapped heading with enough words to occupy more than a single row\n\n" +
		strings.Repeat("Following text.\n\n", 16)})
	m := newModel("", nil, file, config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 42, Height: 16})
	headingRow := slices.IndexFunc(m.doc.Plain, func(row string) bool { return strings.Contains(row, "Wrapped heading") })
	if headingRow < 1 {
		t.Fatal("wrapped heading did not render after the introductory text")
	}
	press(m, "#", "w", "r", "a", "p", "enter")
	if m.top() != headingRow {
		t.Fatalf("jump landed at row %d, want first rendered heading row %d", m.top(), headingRow)
	}
}

func TestContentsJumpsOnClickOrEnter(t *testing.T) {
	dir := t.TempDir()
	body := strings.Repeat("A paragraph.\n\n", 30)
	write(t, dir, map[string]string{"a.md": "# First\n\n" + body + "## Second\n\n" + body + "## Third\n\n" + body, "b.md": "# Another file"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 24})
	_, contents, _ := m.layout()
	rows := contents.inner()

	// Hovering over a heading must not jump or steal focus.
	send(m, tea.MouseMotionMsg{X: rows.x, Y: rows.y + 1})
	if m.focus == tocPane || m.top() != 0 || m.toc.mark != 0 {
		t.Fatalf("hover jumped: focus=%v top=%d mark=%d", m.focus, m.top(), m.toc.mark)
	}

	// Clicking a heading jumps to it and updates the current anchor mark.
	send(m, tea.MouseClickMsg{X: rows.x, Y: rows.y + 1, Button: tea.MouseLeft})
	if m.focus != tocPane || m.toc.cur() != 1 || m.top() != m.doc.Headings[1].Line || m.toc.mark != 1 {
		t.Fatalf("click heading 1: focus=%v cur=%d top=%d mark=%d", m.focus, m.toc.cur(), m.top(), m.toc.mark)
	}

	// Moving with arrow keys selects without jumping; enter activates the jump.
	press(m, "down")
	if m.toc.cur() != 2 || m.top() != m.doc.Headings[1].Line || m.toc.mark != 1 {
		t.Fatalf("down should not jump: cur=%d top=%d mark=%d", m.toc.cur(), m.top(), m.toc.mark)
	}
	press(m, "enter")
	if m.top() != m.doc.Headings[2].Line || m.toc.mark != 2 {
		t.Fatalf("enter heading 2: top=%d mark=%d", m.top(), m.toc.mark)
	}
}

func TestThemeFilterKeepsPreviewOnEnter(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	original := m.themeName
	press(m, "t", "/", "a", "down")
	selected := m.themeName
	if m.pickCur == 0 {
		t.Fatal("expected second filtered theme")
	}
	press(m, "enter")
	if !m.picking || m.themeFilter.typing || m.themeName != selected {
		t.Fatal("finishing the filter changed the preview")
	}
	press(m, "esc")
	if m.themeName != original {
		t.Fatalf("cancel restored %q, want %q", m.themeName, original)
	}
}

func TestCopySelectedLinkDestination(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 64, Height: 20})
	var copied string
	old := copyText
	t.Cleanup(func() { copyText = old })
	copyText = func(s string) tea.Cmd { copied = s; return nil }
	press(m, "o", "down", "y")
	if !m.listing || copied == "" || copied != m.doc.Links[m.linkCur].Target {
		t.Fatalf("selected link copy %q", copied)
	}
}

func TestPaneTitleClicks(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	f, outline, d := m.layout()
	for _, target := range []struct {
		bounds rect
		pane   pane
	}{{d, docPane}, {outline, tocPane}, {f, filesPane}} {
		send(m, tea.MouseClickMsg{X: target.bounds.x + target.bounds.w/2, Y: target.bounds.y, Button: tea.MouseLeft})
		if m.focus != target.pane {
			t.Errorf("clicking pane title focused %v, want %v", m.focus, target.pane)
		}
	}
}

func TestInlineContentsPreview(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": headed(), "b.md": "# Other"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 25})
	m.scrollTo(4)
	press(m, "2", "/")
	send(m, tea.PasteMsg{Content: "qks"})
	if m.outline == nil || len(m.outline.hits) != 1 || m.top() != m.doc.Headings[3].Line {
		t.Fatal("fuzzy preview did not reach Quick setup")
	}
	if v := ansi.Strip(m.view()); !strings.Contains(v, "contents · 1/6") {
		t.Fatal("missing match count")
	}
	press(m, "esc")
	if m.top() != 4 {
		t.Fatalf("cancel returned to %d", m.top())
	}
	press(m, "/", "q", "enter")
	if m.outline != nil || m.toc.cur() != 3 || m.top() != m.doc.Headings[3].Line {
		t.Fatal("did not keep selected heading")
	}
}

func TestThemeDrawerClicksAfterResize(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 160, Height: 50})
	start := m.themeName
	press(m, "t")
	click := func(label string) {
		t.Helper()
		rows := strings.Split(ansi.Strip(m.view()), "\n")
		for y, row := range rows {
			if before, _, ok := strings.Cut(row, label); ok {
				send(m, tea.MouseClickMsg{X: ansi.StringWidth(before) + 1, Y: y, Button: tea.MouseLeft})
				return
			}
		}
		t.Fatalf("missing target %s", label)
	}
	click("Light")
	if m.pickGroup != 1 {
		t.Fatal("docked tab click missed")
	}
	send(m, tea.WindowSizeMsg{Width: 60, Height: 25})
	click("copper-light")
	if m.themeName != "copper-light" {
		t.Fatalf("centered row click selected %s", m.themeName)
	}
	click("Cancel")
	if m.picking || m.themeName != start {
		t.Fatal("failed to cancel mouse preview")
	}
	press(m, "t")
	click("Light")
	click("copper-light")
	click("Apply")
	if m.picking || m.themeName != "copper-light" {
		t.Fatal("failed to apply mouse preview")
	}
}
