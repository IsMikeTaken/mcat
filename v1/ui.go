package main

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"mark/internal/config"
	"mark/internal/doc"
	"mark/internal/history"
	"mark/internal/keys"
	"mark/internal/lru"
	"mark/internal/theme"
)

const minSideW = 72 // narrower terminals hide the sidebar

// styles is the active theme. It is set at startup and on config reload, never while drawing.
var styles = theme.NewStyles(theme.Builtin["monochrome"])

// renderDelay is how long the document waits after the last theme step or resize before it is rendered
// again, so holding a key or dragging a window edge costs one render, not one per event.
const renderDelay = 150 * time.Millisecond

// renderMsg asks for the deferred render. Only the newest one (gen == model.gen) renders; older ones are dropped.
type renderMsg struct{ gen int }

func rerender(gen int) tea.Cmd {
	return tea.Tick(renderDelay, func(time.Time) tea.Msg { return renderMsg{gen} })
}

// copyText puts text on the clipboard via OSC 52, which the terminal handles; tests swap it out. Writing
// it from Update is safe: it goes to os.Stdout, the file Bubble Tea renders to, and Go holds a write lock
// on a file for the whole of each Write, so it never lands inside a frame (TestCopyWholeWrites).
var copyText = termenv.Copy

type pane int

const (
	filesPane pane = iota
	tocPane
	docPane
)

// context decides the status pill and which keys the hint line offers. The first three match the panes.
type uiContext int

const (
	ctxFiles uiContext = iota
	ctxOutline
	ctxDoc
	ctxFind
	ctxTheme
	ctxHelp
	ctxLint
	ctxLinks
	contexts
)

var contextNames = [contexts]string{"FILES", "OUTLINE", "DOC", "FIND", "THEME", "HELP", "LINT", "LINKS"}

type model struct {
	root    string   // directory being browsed; "" when a single file was given
	pending string   // file to open once the terminal size is known
	paths   []string // supported files under root; the sidebar shows when there are two or more
	tree    *node
	rows    []*node // visible tree rows, parallel to files.items
	treeW   int     // widest tree label
	docRel  string  // open file relative to root, as in the tree
	files   list
	toc     list
	doc     *doc.Doc
	vp      viewport.Model // the document's scroll position; mark draws the rows itself (docRow)
	w, h    int
	focus   pane
	history []string
	link    int // link picked with [ / ], -1 for none

	find    textinput.Model
	finding bool
	matches []doc.Span
	match   int

	selA, selB          doc.Pos
	selecting, selected bool
	ptr                 doc.Pos // the screen cell under the mouse pointer (line = y, col = x), for hover
	ptrIn               bool    // the pointer has been seen over the window

	remember    bool           // history.remember: the place is saved on quit
	historyFile string         // where; "" touches nothing (tests)
	opened      string         // the path given on the command line, absolute: the history's key
	resume      *history.Place // where to go when the first file shows, from the history

	msg string // one-off status message

	stale bool            // the document needs rendering again for the current theme or width
	gen   int             // bumped by every render request and every open; a renderMsg for an older gen is dropped
	full  map[string]bool // files over renderLimit the user asked to render anyway (R)
	cache *lru.Cache[docKey, *doc.Doc]
	cfg   int             // config generation, bumped on every apply
	prof  termenv.Profile // the terminal's colours: lipgloss's detection, which honours NO_COLOR
	fg    *job            // the render the user is waiting for
	pf    *job            // a prefetch of the hovered file
	jobs  int             // last job id
	hover string          // file under the cursor, for prefetching
	pgen  int             // bumped when hover changes; a prefetchMsg for an older one is dropped
	cmds  []tea.Cmd       // commands started while handling a message, returned by Update

	spin     spinner.Model // turns while the render the user waits for runs
	spinning bool          // its tick is running
	msgGen   int           // bumped with every new message; a msgExpireMsg for an older one is dropped

	keys  keys.KeyMap
	help  help.Model
	sideW int // minimum sidebar width; it widens to fit file names

	themes    map[string]theme.Theme
	theme     theme.Theme
	themeName string
	groups    [3][]string       // theme picker groups: dark, light, custom
	swatches  map[string]string // per theme, built once
	pickGroup int
	orphans   []config.Orphan // missing themes the config names: asked about, over everything, until answered
	picking   bool            // theme picker open
	pickCur   int
	saved     theme.Theme // theme to return to if the picker is cancelled
	savedName string
	showHelp  bool
	linting   bool // lint results open
	listing   bool // link list open
	linkCur   int
	issues    []doc.Issue // of the open file
	lintCur   int
	cfgFile   string           // where remembered settings go; "" for none
	hints     [contexts]string // key hint line per context
	pills     [contexts]string // status pill per context
	fullHelp  []string         // the ? overlay's lines
	helpFrom  uiContext        // where ? was pressed: its keys come first
	helpTop   int              // first help line shown, when it doesn't all fit
}

func newModel(root string, files []string, file string, s config.Settings) *model {
	m := &model{root: root, pending: file, paths: files, link: -1, find: textinput.New(), help: help.New(), spin: spinner.New(spinner.WithSpinner(spinner.Dot)), full: map[string]bool{}, prof: lipgloss.ColorProfile(), cache: lru.New[docKey, *doc.Doc](docCacheSize)}
	m.find.Prompt = "find: "
	m.files, m.toc = newList(""), newList("no headings")
	if len(files) > 1 {
		slash := make([]string, len(files))
		for i, f := range files {
			slash[i] = filepath.ToSlash(f)
		}
		m.tree = buildTree(slash)
		m.treeW = m.tree.width()
	}
	m.apply(s)
	switch {
	case !m.multi() || s.Focus == "document":
		m.focus = docPane
	case s.Focus == "contents":
		m.focus = tocPane
	default:
		m.focus = filesPane
	}
	return m
}

// multi reports split view: a directory with at least two files. Otherwise the document gets the whole width.
func (m *model) multi() bool { return len(m.paths) > 1 }

// apply switches to new settings. Only called at startup and on config reload.
func (m *model) apply(s config.Settings) {
	m.cache.Clear() // a custom theme may have been redefined under the same name
	m.cfg++
	m.cfgFile = s.File
	m.keys, m.sideW, m.themes = s.Keys, s.SidebarWidth, s.Themes
	m.remember, m.historyFile = s.Remember, s.HistoryFile
	m.orphans = s.Orphans
	if !m.remember && m.historyFile != "" { // opted out: nothing is left behind
		if removed, err := history.Forget(m.historyFile); err != nil {
			m.msg = styles.Warning.Wrap("couldn't remove the history: " + err.Error())
		} else if removed {
			m.msg = "history off: removed " + config.TildePath(m.historyFile)
		}
	}
	m.swatches, m.groups = map[string]string{}, [3][]string{{"monochrome"}, {"monochrome"}, nil} // monochrome suits both
	for _, n := range config.ThemeNames(s.Themes) {
		m.swatches[n] = theme.Swatch(s.Themes[n])
		_, builtIn := theme.Builtin[n]
		switch {
		case !builtIn:
			m.groups[2] = append(m.groups[2], n)
		case n == "monochrome":
		case s.Themes[n].Markdown == "light":
			m.groups[1] = append(m.groups[1], n)
		default:
			m.groups[0] = append(m.groups[0], n)
		}
	}
	m.setTheme(s.Theme, s.ThemeName)
}

// setTheme compiles the theme's styles and redraws the panes at once. The document carries theme colours in
// its code boxes and markdown, so it is rendered again after renderDelay. Never called while drawing.
func (m *model) setTheme(t theme.Theme, name string) {
	m.theme, m.themeName = t, name
	styles = theme.NewStyles(t)
	m.help.Styles = styles.Help
	m.refreshTree()
	m.buildHints()
	m.stale = m.doc != nil
}

// buildHints pre-renders the footer pieces for every context; View only picks one.
func (m *model) buildHints() {
	k := m.keys
	nav := func(desc string) key.Binding {
		return keys.Display(keys.First(k.Nav.Up)+"/"+keys.First(k.Nav.Down), desc)
	}
	sets := [contexts][]key.Binding{
		ctxFiles:   {nav("navigate"), keys.Relabel(k.Nav.Open, "open/toggle"), k.Global.Edit, k.Global.Theme, k.Global.Help},
		ctxOutline: {nav("navigate"), keys.Relabel(k.Nav.Open, "jump"), k.Panes.Next, k.Global.Theme, k.Global.Help},
		ctxDoc:     {nav("scroll"), keys.Display(keys.First(k.Links.Prev)+"/"+keys.First(k.Links.Next), "link"), k.Links.List, k.Global.Find, k.Global.Help},
		ctxFind:    {keys.Display("enter", "keep"), keys.Display("esc", "clear"), k.Global.NextMatch, k.Global.PrevMatch},
		ctxTheme:   {nav("preview"), keys.Display(keys.First(k.Picker.PrevGroup)+"/"+keys.First(k.Picker.NextGroup), "dark/light/custom"), keys.Display("enter", "apply"), keys.Display("esc", "cancel")},
		ctxHelp:    {nav("scroll"), keys.Relabel(k.Global.Help, "close"), keys.Display("esc", "close")},
		ctxLint:    {nav("choose"), keys.Display("enter", "jump"), keys.Relabel(k.Global.Edit, "edit here"), keys.Display("esc", "close")},
		ctxLinks:   {nav("choose"), keys.Display("enter", "follow"), keys.Display("esc", "close")},
	}
	m.help.Width = max(m.w-1, 0)
	for c, set := range sets {
		// cut to the screen: bubbles v1 help adds an item that doesn't fit when even "…" wouldn't
		m.hints[c] = ansi.Truncate(" "+m.help.ShortHelpView(set), m.w, "…")
		m.pills[c] = styles.Pill.Wrap(" " + contextNames[c] + " ")
	}
	m.help.Width = 0
	m.fullHelp = nil // built when ? opens it: it's the slow part, and rarely needed
	if m.showHelp {
		m.fullHelp = m.helpLines(m.helpW())
		m.clampHelp() // a wider screen packs the keys into fewer lines
	}
}

func (m *model) context() uiContext {
	switch {
	case m.showHelp:
		return ctxHelp
	case m.linting:
		return ctxLint
	case m.listing:
		return ctxLinks
	case m.picking:
		return ctxTheme
	case m.finding:
		return ctxFind
	}
	return uiContext(m.focus)
}

// refreshTree rebuilds the visible rows after a folder toggles or the open file changes.
func (m *model) refreshTree() {
	if m.tree == nil {
		return
	}
	m.rows = m.tree.visible(m.rows[:0])
	labels := make([]string, len(m.rows))
	m.files.mark = -1
	for i, n := range m.rows {
		labels[i] = n.label()
		if n.path == m.docRel {
			m.files.mark = i
		}
	}
	m.files.setItems(labels)
}

// activate opens a file row or toggles a folder row.
func (m *model) activate(i int) {
	n := m.rows[i]
	if n.dir {
		n.open = !n.open
		m.refreshTree()
		return
	}
	m.open(filepath.Join(m.root, filepath.FromSlash(n.path)), how{remember: true})
}

// collapse closes the folder under the cursor, or moves to the folder the cursor is in.
func (m *model) collapse() {
	n := m.rows[m.files.cur()]
	if n.dir && n.open {
		n.open = false
		m.refreshTree()
		return
	}
	for i, r := range m.rows {
		if r == n.parent {
			m.files.selectItem(i)
		}
	}
}

// rect is a pane's outer box; inner() is the area inside its border.
type rect struct{ x, y, w, h int }

func (r rect) has(x, y int) bool { return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h }
func (r rect) inner() rect       { return rect{r.x + 1, r.y + 1, max(r.w-2, 0), max(r.h-2, 0)} }

// layout: in split view, files above contents on the left and the document on the right; otherwise the
// document alone. Below are the status line and the key hints. Hidden panes get an empty rect.
func (m *model) layout() (files, toc, doc rect) {
	bodyH := max(m.h-2, 3)
	if !m.multi() || m.w < minSideW {
		return rect{}, rect{}, rect{0, 0, m.w, bodyH}
	}
	sw := m.sideW // wider terminals give the sidebar more room, as in mark2
	switch {
	case m.w >= 160:
		sw = max(sw, 32)
	case m.w >= 120:
		sw = max(sw, 28)
	}
	sw = min(max(sw, m.treeW+5), m.w/2) // label + cursor gutter + borders
	files = rect{0, 0, sw, bodyH / 2}
	return files, rect{0, files.h, sw, bodyH - files.h}, rect{sw, 0, m.w - sw, bodyH}
}

func (m *model) docArea() rect { _, _, d := m.layout(); return d.inner() }
func (m *model) viewH() int    { return max(m.docArea().h, 1) }

func (m *model) paneAt(x, y int) (pane, bool) {
	f, t, d := m.layout()
	for p, r := range []rect{f, t, d} {
		if r.has(x, y) {
			return pane(p), true
		}
	}
	return 0, false
}

// Init starts the timer for a message set before the program started.
func (m *model) Init() tea.Cmd { return m.fade() }

// msgDelay is how long a status message stays; warnings stay until the next key.
const msgDelay = 4 * time.Second

// msgExpireMsg clears the status message it was started for.
type msgExpireMsg struct{ gen int }

// sticky says the message is a warning or an error, which waits for the reader.
func (m *model) sticky() bool { return strings.HasPrefix(m.msg, styles.Warning.On) }

// fade starts the timer that clears a new message, unless it is sticky.
func (m *model) fade() tea.Cmd {
	m.msgGen++
	if m.msg == "" || m.sticky() {
		return nil
	}
	gen := m.msgGen
	return tea.Tick(msgDelay, func(time.Time) tea.Msg { return msgExpireMsg{gen} })
}

// loading is the note for the render the user waits for: the spinner, the file and how long it has taken.
func (m *model) loading() string {
	return styles.Mark.Wrap(m.spin.View()) + " rendering " + filepath.Base(m.fg.key.path) +
		fmt.Sprintf(" · %.1f s", time.Since(m.fg.start).Seconds())
}

// Update handles a message, then starts the deferred render if the document went stale. A new request
// supersedes the pending one, so a burst of theme steps or resizes ends in a single render.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	before := m.msg
	cmd := m.update(msg)
	if m.msg != before {
		m.cmds = append(m.cmds, m.fade())
	}
	if m.fg != nil && !m.spinning {
		m.spinning = true
		m.cmds = append(m.cmds, m.spin.Tick)
	}
	if m.stale {
		m.stale = false
		if k, err := m.keyFor(m.doc.Path); err == nil && m.cached(k) {
			m.reload() // rendered before for this theme and width: no need to wait
		} else {
			m.gen++
			m.cmds = append(m.cmds, rerender(m.gen))
		}
	}
	m.sizeLists()
	m.markHeading()
	m.watchHover()
	cmds := append(m.cmds, cmd)
	m.cmds = nil
	return m, tea.Batch(cmds...)
}

func (m *model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case renderMsg:
		if msg.gen == m.gen && m.doc != nil {
			m.reload()
		}
	case loadedMsg:
		m.loaded(msg)
	case slowMsg:
		if m.fg != nil && m.fg.id == msg.id {
			m.fg.slow = true
		}
	case prefetchMsg:
		m.prefetch(msg)
	case tea.WindowSizeMsg:
		oldW := m.docArea().w
		m.w, m.h = msg.Width, msg.Height
		m.buildHints()
		if m.pending != "" {
			h := how{}
			if r := m.resume; r != nil { // back where the reader was last time
				h.then = func() { m.scrollTo(r.Line(m.doc)) }
				m.resume = nil
			}
			m.open(m.pending, h)
			m.pending = ""
		} else if m.doc != nil && m.docArea().w != oldW {
			m.stale = true // until then the old lines are cut to the new width
		}
		if f, t, _ := m.layout(); (m.focus == filesPane && f.w == 0) || (m.focus == tocPane && t.w == 0) {
			m.focus = docPane // the sidebar went away
		}
	case ConfigReloadedMsg:
		m.apply(msg.settings)
		m.msg = "config reloaded"
		if len(msg.warnings) > 0 {
			m.msg = styles.Warning.Wrap("config: " + strings.Join(msg.warnings, "; "))
		}
	case ConfigSavedMsg:
		m.msg = msg.what + " saved to " + config.TildePath(msg.path)
		if msg.err != nil {
			m.msg = styles.Warning.Wrap("couldn't save " + msg.what + ": " + msg.err.Error())
		}
	case BrowserOpenedMsg:
		m.msg = "opened " + msg.url
		if msg.err != nil {
			m.msg = styles.Warning.Wrap("browser: " + msg.err.Error())
		}
	case FileModifiedMsg:
		switch {
		case msg.err != nil:
			m.msg = styles.Warning.Wrap("editor: " + msg.err.Error())
		case m.doc != nil && m.doc.Path == msg.path:
			m.open(msg.path, how{keep: true, then: func() { m.msg = "reloaded " + filepath.Base(msg.path) }})
		}
	case tea.MouseMsg:
		m.mouse(tea.MouseEvent(msg))
	case tea.KeyMsg:
		if m.sticky() { // a warning stays until the reader does something
			m.msg = ""
		}
		return m.key(msg)
	case spinner.TickMsg:
		if m.fg == nil { // nothing to wait for: the spinner stops until the next render
			m.spinning = false
			return nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return cmd
	case msgExpireMsg:
		if msg.gen == m.msgGen && !m.sticky() {
			m.msg = ""
		}
	}
	return nil
}

// rememberPlace saves the file on screen and the place in it under the opened path, when history is on.
// main calls it with the final model, after the program has ended.
func (m *model) rememberPlace() error {
	if !m.remember || m.historyFile == "" || m.opened == "" || m.doc == nil {
		return nil
	}
	p := history.PlaceOf(m.doc, m.top())
	p.File, _ = filepath.Abs(m.doc.Path)
	return history.Save(m.historyFile, m.opened, p)
}

// show puts a rendered file on screen. k is what it was rendered for: if the width, theme or file changed
// while it rendered, it is rendered again after renderDelay.
func (m *model) show(d *doc.Doc, k docKey, h how) {
	if h.remember && m.doc != nil {
		m.history = append(m.history, m.doc.Path)
	}
	top, toc := m.top(), m.toc
	m.doc, m.link, m.selected, m.matches = d, -1, false, nil
	m.scrollTo(0)
	m.toc = newList("no headings")
	labels := make([]string, len(d.Headings))
	for i, h := range d.Headings {
		labels[i] = strings.Repeat("  ", h.Level-1) + h.Title
	}
	m.toc.setItems(labels)
	if h.keep { // headings may have changed in an edit, so the list is rebuilt and only the position kept
		m.toc.selectItem(toc.cur())
		m.scrollTo(top)
		m.search()
	}
	if m.tree != nil {
		m.docRel = ""
		if rel, err := filepath.Rel(m.root, d.Path); err == nil {
			m.docRel = filepath.ToSlash(rel)
			m.tree.openTo(m.docRel) // reveal it if it sits in a closed folder
		}
		m.refreshTree()
		if m.files.mark >= 0 {
			m.files.selectItem(m.files.mark)
		}
	}
	if now, err := m.keyFor(d.Path); err == nil && now != k {
		m.stale = true
	}
	if h.then != nil {
		h.then()
	}
}

// markHeading marks the heading being read, the last one at or above the top line, for the contents list.
// Update calls it after every message, so View only reads it.
func (m *model) markHeading() {
	if m.doc != nil {
		m.toc.mark = sort.Search(len(m.doc.Headings), func(i int) bool { return m.doc.Headings[i].Line > m.top() }) - 1
	}
}

// sizeLists fits the sidebar lists to their panes; Update calls it after every message, so View never has to.
func (m *model) sizeLists() {
	f, t, _ := m.layout()
	fi, ti := f.inner(), t.inner()
	m.files.resize(fi.w, fi.h)
	m.toc.resize(ti.w, ti.h)
}

// reload renders the open file again for the current theme and width, keeping the reader's place.
func (m *model) reload() { m.open(m.doc.Path, how{keep: true}) }

// top is the first visible document line.
func (m *model) top() int { return m.vp.YOffset }

// scrollTo puts line t at the top; the viewport keeps it in range.
func (m *model) scrollTo(t int) {
	m.fitViewport()
	m.vp.SetYOffset(t)
}

// fitViewport sizes the viewport to the document's area and length.
func (m *model) fitViewport() {
	m.vp.Width, m.vp.Height = m.docArea().w, m.viewH()
	if n := len(m.doc.Lines); m.vp.TotalLineCount() != n {
		m.vp.SetContent(strings.Repeat("\n", max(n-1, 0))) // only the length matters: docRow draws the lines
	}
}

// reveal scrolls only if the line is off screen.
func (m *model) reveal(line int) {
	if line < m.top() || line >= m.top()+m.viewH() {
		m.scrollTo(line - m.viewH()/3)
	}
}

func (m *model) follow(target string) {
	if doc.IsExternal(target) {
		if !webLink(target) {
			m.msg = "won't open " + target + ": only http, https and mailto links"
			return
		}
		m.msg = "opening " + target
		m.cmds = append(m.cmds, openURL(target))
		return
	}
	file, anchor := doc.Resolve(m.doc.Path, target)
	switch {
	case file == "":
		m.jump(anchor)
	case !doc.Supported(file):
		m.msg = "can't open " + file + ": only .md, .markdown and .txt files"
	default:
		m.open(file, how{remember: true, then: func() { m.jump(anchor) }})
	}
}

// jump scrolls to the heading with this anchor, if any.
func (m *model) jump(anchor string) {
	if anchor == "" {
		return
	}
	for _, h := range m.doc.Headings {
		if doc.Slug(h.Title) == strings.ToLower(anchor) {
			m.scrollTo(h.Line)
			return
		}
	}
	m.msg = "no heading #" + anchor
}

func (m *model) back() {
	if len(m.history) == 0 {
		m.msg = "no previous file"
		return
	}
	last := m.history[len(m.history)-1]
	m.history = m.history[:len(m.history)-1]
	m.open(last, how{})
}

func (m *model) search() {
	m.matches = nil
	if q := m.find.Value(); q != "" {
		m.matches = m.doc.Find(q)
	}
	if len(m.matches) == 0 {
		return
	}
	m.match = sort.Search(len(m.matches), func(i int) bool { return m.matches[i].Line >= m.top() }) % len(m.matches)
	m.reveal(m.matches[m.match].Line)
}

func (m *model) step(d int) {
	if n := len(m.matches); n > 0 {
		m.match = (m.match + d + n) % n
		m.reveal(m.matches[m.match].Line)
	}
}

func (m *model) stepLink(d int) {
	n := len(m.doc.Links)
	if n == 0 {
		m.msg = "no links in this file"
		return
	}
	if m.link < 0 && d < 0 {
		m.link = 0
	}
	m.link = (m.link + d + n) % n
	l := m.doc.Links[m.link]
	m.reveal(l.Line)
	m.msg = "link: " + l.Target + "  (enter to open)"
}

// cycle moves focus through the visible panes.
func (m *model) cycle(d int) {
	f, t, _ := m.layout()
	var panes []pane
	for p, r := range []rect{f, t} {
		if r.w > 0 {
			panes = append(panes, pane(p))
		}
	}
	panes = append(panes, docPane)
	for i, p := range panes {
		if p == m.focus {
			m.focus = panes[(i+d+len(panes))%len(panes)]
			return
		}
	}
}

func (m *model) key(k tea.KeyMsg) tea.Cmd {
	g := m.keys.Global
	if m.doc == nil { // the first file is still rendering
		if key.Matches(k, g.Quit) {
			return tea.Quit
		}
		return nil
	}
	switch {
	case len(m.orphans) > 0:
		if key.Matches(k, g.Quit) {
			return tea.Quit
		}
		return m.orphanKey(k)
	case m.showHelp: // the overlay takes every key: ? or esc close it, the movement keys scroll, quit still quits
		if key.Matches(k, g.Quit) {
			return tea.Quit
		}
		m.helpKey(k)
		return nil
	case m.picking:
		m.pickKey(k)
		return nil
	case m.linting:
		return m.lintKey(k)
	case m.listing:
		m.linksKey(k)
		return nil
	case m.finding: // the find box takes typed text, so only esc and enter are special here
		switch k.String() {
		case "esc":
			m.finding, m.matches = false, nil
			m.find.SetValue("")
			return nil
		case "enter":
			m.finding = false
			return nil
		}
		var cmd tea.Cmd
		m.find, cmd = m.find.Update(k)
		m.search()
		return cmd
	}
	m.msg = ""
	switch {
	case key.Matches(k, g.Quit):
		return tea.Quit
	case key.Matches(k, g.Help):
		m.showHelp, m.helpFrom, m.helpTop = true, m.context(), 0
		m.fullHelp = m.helpLines(m.helpW())
	case key.Matches(k, g.Theme):
		m.picking, m.saved, m.savedName = true, m.theme, m.themeName
		m.pickGroup, m.pickCur = 0, 0
		for g := len(m.groups) - 1; g >= 0; g-- { // start on the current theme's group
			if i := slices.Index(m.groups[g], m.themeName); i >= 0 {
				m.pickGroup, m.pickCur = g, i
			}
		}
	case key.Matches(k, g.Edit):
		return edit(m.doc.Path, 0)
	case key.Matches(k, g.Lint):
		m.runLint()
	case key.Matches(k, g.Render):
		m.renderAnyway()
	case key.Matches(k, g.Find):
		m.finding = true
		return m.find.Focus()
	case key.Matches(k, g.Reload):
		return reloadConfig
	case key.Matches(k, m.keys.Panes.Files, m.keys.Panes.Contents, m.keys.Panes.Document):
		p := docPane
		if key.Matches(k, m.keys.Panes.Files) {
			p = filesPane
		} else if key.Matches(k, m.keys.Panes.Contents) {
			p = tocPane
		}
		if f, t, _ := m.layout(); (p == filesPane && f.w == 0) || (p == tocPane && t.w == 0) {
			m.msg = "no sidebar for a single file"
		} else {
			m.focus = p
		}
	case key.Matches(k, m.keys.Links.Next):
		m.stepLink(1)
	case key.Matches(k, m.keys.Links.Prev):
		m.stepLink(-1)
	case key.Matches(k, m.keys.Links.List):
		m.openLinks()
	case key.Matches(k, m.keys.Panes.Next):
		m.cycle(1)
	case key.Matches(k, m.keys.Panes.Prev):
		m.cycle(-1)
	case key.Matches(k, g.Back):
		m.back()
	case key.Matches(k, g.NextMatch):
		m.step(1)
	case key.Matches(k, g.PrevMatch):
		m.step(-1)
	case key.Matches(k, g.Clear):
		m.matches, m.selected, m.link = nil, false, -1
		m.find.SetValue("")
	case m.focus == filesPane && key.Matches(k, m.keys.Nav.Collapse):
		m.collapse()
	case m.focus == filesPane:
		if m.listKey(&m.files, k) {
			m.activate(m.files.cur())
		}
	case m.focus == tocPane:
		if m.listKey(&m.toc, k) {
			m.scrollTo(m.doc.Headings[m.toc.cur()].Line)
		}
	default:
		m.docKey(k)
	}
	return nil
}

// helpKey drives the ? screen: the movement keys scroll it when it doesn't fit, ? or esc close it.
func (m *model) helpKey(k tea.KeyMsg) {
	n, g := m.keys.Nav, m.keys.Global
	h := m.helpH()
	switch {
	case key.Matches(k, g.Help, g.Clear) || k.String() == "esc":
		m.showHelp = false
	case key.Matches(k, n.Up):
		m.helpTop--
	case key.Matches(k, n.Down):
		m.helpTop++
	case key.Matches(k, n.PageUp):
		m.helpTop -= h
	case key.Matches(k, n.PageDown):
		m.helpTop += h
	case key.Matches(k, n.Top):
		m.helpTop = 0
	case key.Matches(k, n.Bottom):
		m.helpTop = len(m.fullHelp)
	}
	m.clampHelp()
}

// clampHelp keeps the help scrolled within its lines.
func (m *model) clampHelp() { m.helpTop = max(min(m.helpTop, len(m.fullHelp)-m.helpH()), 0) }

// openLinks lists the document's links, starting at the picked link or the first one on screen.
func (m *model) openLinks() {
	if len(m.doc.Links) == 0 {
		m.msg = "no links in this file"
		return
	}
	m.listing, m.linkCur = true, m.link
	if m.linkCur < 0 {
		m.linkCur = sort.Search(len(m.doc.Links), func(i int) bool { return m.doc.Links[i].Line >= m.top() }) % len(m.doc.Links)
	}
}

// linksKey drives the link list: enter follows the link, and it stays picked when you come back.
func (m *model) linksKey(k tea.KeyMsg) {
	n, g := m.keys.Nav, m.keys.Global
	switch {
	case key.Matches(k, n.Up):
		m.linkCur = max(m.linkCur-1, 0)
	case key.Matches(k, n.Down):
		m.linkCur = min(m.linkCur+1, len(m.doc.Links)-1)
	case key.Matches(k, n.Top):
		m.linkCur = 0
	case key.Matches(k, n.Bottom):
		m.linkCur = len(m.doc.Links) - 1
	case key.Matches(k, n.Open) || k.String() == "enter":
		m.listing, m.link = false, m.linkCur
		l := m.doc.Links[m.link]
		m.reveal(l.Line)
		m.follow(l.Target)
	case key.Matches(k, g.Clear, g.Quit, m.keys.Links.List) || k.String() == "esc":
		m.listing = false
	}
}

// renderAnyway renders a markdown file that was shown as plain text for being over renderLimit.
// The choice holds for the rest of the session, through resizes and theme changes.
func (m *model) renderAnyway() {
	if !m.doc.Limited {
		m.msg = "already rendered"
		return
	}
	path := m.doc.Path
	m.full[path] = true
	m.open(path, how{then: func() {
		m.search()
		m.msg = "rendered " + filepath.Base(path)
	}})
}

// runLint checks the open file and lists what it finds.
func (m *model) runLint() {
	issues, err := doc.Lint(m.doc.Path)
	switch {
	case err != nil:
		m.msg = "lint: " + err.Error()
	case len(issues) == 0:
		m.msg = "lint: no issues ✓"
	default:
		m.issues, m.lintCur, m.linting = issues, 0, true
	}
}

// lintKey drives the lint list: enter shows the issue in the document, e opens the editor on its line.
func (m *model) lintKey(k tea.KeyMsg) tea.Cmd {
	n, g := m.keys.Nav, m.keys.Global
	switch {
	case key.Matches(k, n.Up):
		m.lintCur = max(m.lintCur-1, 0)
	case key.Matches(k, n.Down):
		m.lintCur = min(m.lintCur+1, len(m.issues)-1)
	case key.Matches(k, g.Edit):
		m.linting = false
		return edit(m.doc.Path, m.issues[m.lintCur].Line)
	case key.Matches(k, n.Open) || k.String() == "enter":
		m.linting = false
		is := m.issues[m.lintCur]
		line := m.doc.RenderedLine(is.Line)
		m.selA, m.selB, m.selected = doc.Pos{Line: line, Col: 0}, doc.Pos{Line: line, Col: m.docArea().w}, true // mark the line; esc clears it
		m.reveal(line)
		m.msg = fmt.Sprintf("line %d: %s", is.Line, is.Text)
	case key.Matches(k, g.Clear, g.Lint, g.Quit) || k.String() == "esc":
		m.linting = false
	}
	return nil
}

// pickKey drives the theme picker: moving previews a theme at once, enter keeps it, esc goes back.
func (m *model) pickKey(k tea.KeyMsg) {
	n, p := m.keys.Nav, m.keys.Picker
	list := m.groups[m.pickGroup]
	switch {
	case key.Matches(k, p.NextGroup, p.PrevGroup):
		d := 1
		if key.Matches(k, p.PrevGroup) {
			d = -1
		}
		m.pickGroup = (m.pickGroup + d + len(m.groups)) % len(m.groups)
		m.pickCur = max(slices.Index(m.groups[m.pickGroup], m.themeName), 0)
		m.previewPick()
	case key.Matches(k, n.Up, n.Down) && len(list) > 0:
		d := 1
		if key.Matches(k, n.Up) {
			d = -1
		}
		m.pickCur = (m.pickCur + d + len(list)) % len(list)
		m.previewPick()
	case key.Matches(k, n.Open) || k.String() == "enter":
		m.picking = false
		m.msg = "theme: " + m.themeName
		if path, name := m.cfgFile, m.themeName; path != "" && name != m.savedName { // remembered for next time
			m.cmds = append(m.cmds, func() tea.Msg {
				return ConfigSavedMsg{"theme " + name, path, config.Set(path, []string{"theme", "name"}, name)}
			})
		}
	case key.Matches(k, m.keys.Global.Clear, m.keys.Global.Theme) || k.String() == "esc":
		m.picking = false
		if m.themeName != m.savedName {
			m.setTheme(m.saved, m.savedName)
		}
	}
}

// previewPick applies the theme under the picker's cursor, if its group has any.
func (m *model) previewPick() {
	if list := m.groups[m.pickGroup]; len(list) > 0 && list[m.pickCur] != m.themeName {
		m.setTheme(m.themes[list[m.pickCur]], list[m.pickCur])
	}
}

// listKey moves a list's cursor and reports whether open was pressed on an item.
func (m *model) listKey(l *list, k tea.KeyMsg) bool {
	n := m.keys.Nav
	switch {
	case key.Matches(k, n.Up):
		l.bl.CursorUp()
	case key.Matches(k, n.Down):
		l.bl.CursorDown()
	case key.Matches(k, n.PageUp):
		l.bl.PrevPage()
	case key.Matches(k, n.PageDown):
		l.bl.NextPage()
	case key.Matches(k, n.Top):
		l.bl.GoToStart()
	case key.Matches(k, n.Bottom):
		l.bl.GoToEnd()
	case key.Matches(k, n.Open):
		return l.count() > 0
	}
	return false
}

func (m *model) docKey(k tea.KeyMsg) {
	n := m.keys.Nav
	m.fitViewport()
	switch {
	case key.Matches(k, n.Up):
		m.vp.ScrollUp(1)
	case key.Matches(k, n.Down):
		m.vp.ScrollDown(1)
	case key.Matches(k, n.PageUp):
		m.vp.PageUp()
	case key.Matches(k, n.PageDown):
		m.vp.PageDown()
	case key.Matches(k, n.Top):
		m.vp.GotoTop()
	case key.Matches(k, n.Bottom):
		m.vp.GotoBottom()
	case key.Matches(k, n.Open):
		if m.link >= 0 {
			m.follow(m.doc.Links[m.link].Target)
		}
	}
}

func (m *model) mouse(e tea.MouseEvent) {
	if m.doc == nil {
		return
	}
	m.ptr, m.ptrIn = doc.Pos{Line: e.Y, Col: e.X}, true // View draws hover from it
	if n, cur := m.overlayRows(); cur != nil {          // a click on a table overlay's row picks it, like enter
		if i := m.overlayRow(n, *cur, e.Y); e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft && i >= 0 {
			*cur = i
			m.cmds = append(m.cmds, m.key(tea.KeyMsg{Type: tea.KeyEnter}))
		}
		return
	}
	if m.showHelp || m.picking || len(m.orphans) > 0 { // keyboard driven; a click closes help
		if e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft {
			m.showHelp = false
		}
		return
	}
	f, t, _ := m.layout()
	fi, ti, di := f.inner(), t.inner(), m.docArea()
	p, inPane := m.paneAt(e.X, e.Y)
	switch {
	case !inPane && !m.selecting:
		return

	case e.Button == tea.MouseButtonWheelUp || e.Button == tea.MouseButtonWheelDown:
		d := 3
		if e.Button == tea.MouseButtonWheelUp {
			d = -3
		}
		switch p {
		case filesPane:
			m.files.page(d)
		case tocPane:
			m.toc.page(d)
		case docPane:
			m.fitViewport()
			if d > 0 {
				m.vp.ScrollDown(d)
			} else {
				m.vp.ScrollUp(-d)
			}
		}

	case e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft:
		m.focus, m.msg = p, ""
		switch {
		case p == filesPane && fi.has(e.X, e.Y) && m.files.at(e.Y-fi.y) >= 0:
			m.files.selectItem(m.files.at(e.Y - fi.y))
			m.activate(m.files.cur())
		case p == tocPane && ti.has(e.X, e.Y) && m.toc.at(e.Y-ti.y) >= 0:
			m.toc.selectItem(m.toc.at(e.Y - ti.y))
			m.scrollTo(m.doc.Headings[m.toc.cur()].Line)
		case p == docPane && di.has(e.X, e.Y):
			at := doc.Pos{Line: m.top() + e.Y - di.y, Col: e.X - di.x}
			if e.Ctrl {
				if l := m.doc.LinkAt(at); l != nil {
					m.follow(l.Target)
				}
				return
			}
			m.selA, m.selB, m.selecting, m.selected = at, at, true, false
		}

	case e.Action == tea.MouseActionMotion && m.selecting:
		if e.Y < di.y { // dragging past an edge scrolls
			m.scrollTo(m.top() - 1)
		} else if e.Y >= di.y+di.h {
			m.scrollTo(m.top() + 1)
		}
		y := max(min(e.Y-di.y, di.h-1), 0)
		m.selB = doc.Pos{Line: m.top() + y, Col: max(min(e.X-di.x, di.w-1), 0)}
		m.selected = m.selB != m.selA

	case e.Action == tea.MouseActionRelease && m.selecting:
		m.selecting = false
		if m.selected {
			text := m.doc.Text(m.selA, m.selB)
			copyText(text)
			m.msg = fmt.Sprintf("copied %d characters", utf8.RuneCountInString(text))
		} else if l := m.doc.LinkAt(m.selA); l != nil { // a click without a drag follows a link, like a browser
			m.follow(l.Target)
		}
	}
}

// mark is a highlighted cell range [from, to) on one line.
type mark struct {
	from, to int
	on, off  string
}

// paint applies sorted highlights in one pass over a styled line. Styling met inside a highlight is held back
// and replayed after it, so the highlight stays readable and the rest of the line keeps its style.
// Where highlights overlap, the earlier one owns the shared cells.
func paint(line string, marks []mark) string {
	if len(marks) == 0 {
		return line
	}
	var b, held strings.Builder
	var state byte
	var cur mark
	col, next, in := 0, 0, false
	for line != "" {
		seq, w, n, st := ansi.DecodeSequence(line, state, nil)
		state, line = st, line[n:]
		if w == 0 {
			if in {
				held.WriteString(seq)
			} else {
				b.WriteString(seq)
			}
			continue
		}
		if in && col >= cur.to {
			b.WriteString(cur.off + held.String())
			held.Reset()
			in = false
		}
		for next < len(marks) && marks[next].to <= col {
			next++
		}
		if !in && next < len(marks) && marks[next].from <= col {
			cur, in = marks[next], true
			next++
			b.WriteString(cur.on)
		}
		b.WriteString(seq)
		col += w
	}
	if in {
		b.WriteString(cur.off + held.String())
	}
	return b.String()
}

func (m *model) docRow(i, w int) string {
	if i >= len(m.doc.Lines) {
		return pad("", w)
	}
	var marks []mark
	if m.selected {
		a, b := m.selA, m.selB
		if b.Line < a.Line || (b.Line == a.Line && b.Col < a.Col) {
			a, b = b, a
		}
		if i >= a.Line && i <= b.Line {
			from, to := 0, w
			if i == a.Line {
				from = a.Col
			}
			if i == b.Line {
				to = b.Col + 1
			}
			marks = append(marks, mark{from, to, styles.Selection.On, styles.Selection.Off})
		}
	}
	if m.link >= 0 && m.doc.Links[m.link].Line == i {
		l := m.doc.Links[m.link]
		marks = append(marks, mark{l.Start, l.End, styles.Link.On, styles.Link.Off})
	}
	for j := sort.Search(len(m.matches), func(j int) bool { return m.matches[j].Line >= i }); j < len(m.matches) && m.matches[j].Line == i; j++ {
		st := styles.Match
		if j == m.match {
			st = styles.Current
		}
		marks = append(marks, mark{m.matches[j].Start, m.matches[j].End, st.On, st.Off})
	}
	if at, onDoc := m.pointerAt(); onDoc && at.Line == i {
		if l := m.doc.LinkAt(at); l != nil { // the link under the pointer
			marks = append(marks, mark{l.Start, l.End, hover.On, hover.Off})
		}
	}
	slices.SortStableFunc(marks, func(a, b mark) int { return cmp.Compare(a.from, b.from) })
	return pad(paint(m.doc.Lines[i], marks)+theme.Reset, w)
}

// hover marks what the mouse pointer is over: a list or overlay row, a link.
var hover = theme.SGR{On: "\x1b[2;7m", Off: "\x1b[27;22m"}

// pointerAt is the document position under the mouse pointer, and whether it is over the document.
func (m *model) pointerAt() (doc.Pos, bool) {
	da := m.docArea()
	if !m.ptrIn || !da.has(m.ptr.Col, m.ptr.Line) {
		return doc.Pos{Line: -1, Col: -1}, false
	}
	return doc.Pos{Line: m.top() + m.ptr.Line - da.y, Col: m.ptr.Col - da.x}, true
}

// overlayHover is the open table overlay's row under the mouse pointer, or -1.
func (m *model) overlayHover() int {
	if n, cur := m.overlayRows(); cur != nil && m.ptrIn {
		return m.overlayRow(n, *cur, m.ptr.Line)
	}
	return -1
}

// overlayRows is the open table overlay's row count and its cursor, or nil when none is open.
func (m *model) overlayRows() (int, *int) {
	switch {
	case m.listing:
		return len(m.doc.Links), &m.linkCur
	case m.linting:
		return len(m.issues), &m.lintCur
	}
	return 0, nil
}

// overlayRow is the row of a table overlay (n rows, cursor cur) on screen row y, or -1. It follows
// tableBox: the rows in view (window) framed with a border, header and rule, centred in the body.
// shortcut: rows count across the whole screen width, not just the box; check x if that ever misleads.
func (m *model) overlayRow(n, cur, y int) int {
	_, _, d := m.layout()
	h := max(min(n, max(m.h-10, 3)), 0)
	top := max(min(cur-h/2, n-h), 0)
	if r := y - max((d.h-(h+4))/2, 0) - 3; r >= 0 && r < h {
		return top + r
	}
	return -1
}

// status is the top footer line: mode pill, path, message, position.
func (m *model) status() string {
	c := m.context()
	pill := m.pills[c]
	if c == ctxFind {
		return pill + " " + m.find.View()
	}
	left := " " + m.title()
	switch {
	case m.msg != "":
		left += "  " + m.msg
	case len(m.matches) > 0:
		left += fmt.Sprintf("  match %d/%d", m.match+1, len(m.matches))
	case m.find.Value() != "":
		left += "  no matches"
	case m.doc.Limited:
		left += "  " + styles.Muted.Wrap(fmt.Sprintf("plain text mode: over the %d MiB render limit · %s renders it", doc.RenderLimit>>20, keys.First(m.keys.Global.Render)))
	}
	if m.fg != nil && m.fg.slow {
		left += "  " + m.loading()
	}
	n, end := len(m.doc.Lines), min(m.top()+m.viewH(), len(m.doc.Lines))
	pct := 100
	if n > m.viewH() {
		pct = m.top() * 100 / (n - m.viewH())
	}
	right := fmt.Sprintf("%d–%d/%d  %3d%% ", m.top()+1, end, n, pct)
	return pill + pad(left, m.w-ansi.StringWidth(pill)-ansi.StringWidth(right)) + styles.Muted.Wrap(right)
}

func (m *model) title() string {
	if rel, err := filepath.Rel(m.root, m.doc.Path); m.root != "" && err == nil {
		return rel
	}
	return filepath.Base(m.doc.Path)
}

// hoverRow is the item of l under the mouse pointer when it is inside the list's area in, or -1.
func (m *model) hoverRow(l *list, in rect) int {
	if m.ptrIn && in.has(m.ptr.Col, m.ptr.Line) {
		return l.at(m.ptr.Line - in.y)
	}
	return -1
}

func (m *model) View() string {
	if m.doc == nil { // the first file is still rendering, or failed to
		if m.msg != "" {
			return pad(" "+m.msg, m.w)
		}
		if m.fg != nil {
			return pad(" "+m.loading(), m.w)
		}
		return pad(" rendering…", m.w)
	}
	f, t, d := m.layout()
	fi, ti, di := f.inner(), t.inner(), d.inner()

	var side []string
	if f.w > 0 {
		side = frame("Files", m.files.view(fi.h, fi.w, m.focus == filesPane, m.hoverRow(&m.files, fi)), f.w, m.focus == filesPane, m.files.top(), m.files.count())
		side = append(side, frame("Contents", m.toc.view(ti.h, ti.w, m.focus == tocPane, m.hoverRow(&m.toc, ti)), t.w, m.focus == tocPane, m.toc.top(), m.toc.count())...)
	}
	rows := make([]string, di.h)
	for r := range rows {
		rows[r] = m.docRow(m.top()+r, di.w)
	}
	if m.doc.Empty {
		rows[di.h/2] = styles.Muted.Wrap(pad(strings.Repeat(" ", max(di.w-18, 0)/2)+"This file is empty", di.w))
	}
	body := frame(m.title(), rows, d.w, m.focus == docPane, m.top(), len(m.doc.Lines))
	for r := range side {
		body[r] = side[r] + body[r]
	}
	switch {
	case len(m.orphans) > 0:
		m.overlay(body, m.orphanBox())
	case m.showHelp:
		m.overlay(body, m.helpBox())
	case m.picking:
		m.overlay(body, m.pickerBox())
	case m.linting:
		m.overlay(body, m.lintBox())
	case m.listing:
		m.overlay(body, m.linksBox())
	}
	return strings.Join(body, "\n") + "\n" + m.status() + "\n" + m.hints[m.context()]
}

// overlay draws box centred over the body rows.
func (m *model) overlay(body, box []string) {
	if len(box) == 0 {
		return
	}
	bw := ansi.StringWidth(box[0])
	x, y := max((m.w-bw)/2, 0), max((len(body)-len(box))/2, 0)
	for i, l := range box {
		if r := y + i; r < len(body) {
			body[r] = ansi.Truncate(body[r], x, "") + theme.Reset + l + theme.Reset + ansi.TruncateLeft(body[r], x+bw, "")
		}
	}
}

// helpW and helpH are the room the ? screen has inside its frame.
func (m *model) helpW() int { return max(m.w-6, 20) }
func (m *model) helpH() int { return max(m.h-4, 1) }

// helpBox frames the keys by section, scrolled to helpTop when they don't all fit.
func (m *model) helpBox() []string {
	w := 0
	for _, l := range m.fullHelp {
		w = max(w, ansi.StringWidth(l))
	}
	w = min(w+4, m.w)
	shown := m.fullHelp[m.helpTop:min(m.helpTop+m.helpH(), len(m.fullHelp))]
	rows := make([]string, len(shown))
	for i, l := range shown {
		rows[i] = " " + pad(l, w-4) + " "
	}
	return frame(m.helpTitle(), rows, w, true, m.helpTop, len(m.fullHelp))
}

// window is the part of rows, at most h long, that keeps cur in view, and where it starts.
func window[T any](rows []T, cur, h int) ([]T, int) {
	h = max(min(h, len(rows)), 0)
	top := max(min(cur-h/2, len(rows)-h), 0)
	return rows[top : top+h], top
}

// tableBox frames rows as a bubbles table (header, rule, the row at cur selected) that scrolls to keep cur in
// view, at most h rows tall and w wide. The first columns are as wide as their widest cell, the last takes
// the rest.
func tableBox(title string, headers []string, rows [][]string, cur, hoverAt, w, h int) []string {
	inner := w - 3                      // the frame's borders and a cell of margin
	widths := make([]int, len(headers)) // content widths: the table pads each column by two cells
	last := len(widths) - 1
	for c := range last {
		widths[c] = ansi.StringWidth(headers[c])
		for _, r := range rows {
			widths[c] = max(widths[c], ansi.StringWidth(r[c]))
		}
	}
	widths[last] = inner - 2
	for c := range last {
		widths[last] -= widths[c] + 2
	}
	widths[last] = max(widths[last], 1)
	win, top := window(rows, cur, max(h, 1))
	lines := tableLines(headers, widths, win, cur-top)
	if r := hoverAt - top; hoverAt >= 0 && hoverAt != cur && r >= 0 && r < len(win) { // the row under the pointer
		lines[2+r] = hover.Wrap(ansi.Strip(lines[2+r]))
	}
	for i, l := range lines {
		lines[i] = pad(" "+l, w-2)
	}
	return frame(title, lines, w, true, top, len(rows)+2)
}

// tableLines lays rows out as a bubbles table: a header with a rule under it, then the rows with the one at
// cur selected. widths are the columns' widths, each followed by two cells of padding. The caller picks the
// rows in view (window), so the overlay's scrollbar and title count stay its own.
func tableLines(headers []string, widths []int, rows [][]string, cur int) []string {
	cols, w := make([]table.Column, len(headers)), 0
	for i, h := range headers {
		cols[i] = table.Column{Title: h, Width: widths[i]}
		w += widths[i] + 2
	}
	trs := make([]table.Row, len(rows))
	for i, r := range rows {
		trs[i] = r
	}
	t := table.New(table.WithColumns(cols), table.WithRows(trs), table.WithStyles(styles.Grid), table.WithFocused(true), table.WithWidth(w))
	t.SetHeight(len(rows) + 2) // the header and its rule
	t.SetCursor(cur)
	return strings.Split(t.View(), "\n")
}

var groupNames = [3]string{"Dark", "Light", "Custom"}

// pickerBox shows the picker's group tabs over the themes of the current group, each with its colours.
// The theme under the cursor is already applied. The box keeps one height as groups change.
func (m *model) pickerBox() []string {
	const nameW = 24
	w := min(48, m.w) // rows and frame the same width, also on a narrow screen
	var tabs strings.Builder
	for g, name := range groupNames {
		if g == m.pickGroup {
			tabs.WriteString(styles.Pill.Wrap(" "+name+" ") + " ")
		} else {
			tabs.WriteString(styles.Muted.Wrap(" "+name+" ") + " ")
		}
	}
	list := m.groups[m.pickGroup]
	rows := make([]string, len(list))
	for i, name := range list {
		gutter, label := "  ", name
		if i == m.pickCur {
			gutter, label = styles.Mark.Wrap("› "), styles.Mark.Wrap(name)
		}
		rows[i] = pad(" "+gutter+pad(label, nameW)+m.swatches[name], w-2)
	}
	if len(list) == 0 {
		rows = []string{
			styles.Muted.Wrap(pad("  No custom themes yet. Add a file to", w-2)),
			styles.Muted.Wrap(pad("  "+config.TildePath(config.ThemesDir([]string{config.Path()}))+" with from:", w-2)),
		}
	}
	h := 0
	for _, g := range m.groups {
		h = max(h, len(g))
	}
	h = min(h, max(m.h-10, 3))
	win, top := window(rows, m.pickCur, h)
	for len(win) < h {
		win = append(win, pad("", w-2))
	}
	title := fmt.Sprintf("Theme · %s %d/%d", strings.ToLower(groupNames[m.pickGroup]), min(m.pickCur+1, len(list)), len(list))
	return frame(title, append([]string{pad(" "+tabs.String(), w-2), pad("", w-2)}, win...), w, true, top, len(rows)+2)
}

// orphanBox asks whether to remove the themes the config names or keeps that can't be shown.
func (m *model) orphanBox() []string {
	w := min(84, m.w)
	rows := []string{pad(" Your config names themes that don't exist, or copy one that doesn't:", w-2), pad("", w-2)}
	for _, o := range m.orphans {
		rows = append(rows, pad(" "+styles.Warning.Wrap("• ")+styles.Muted.Wrap(o.String()), w-2))
	}
	rows = append(rows, pad("", w-2), pad(" "+styles.Mark.Wrap("y")+styles.Muted.Wrap(" remove them for good   ")+styles.Mark.Wrap("n")+styles.Muted.Wrap(" keep them (asked again next time)"), w-2))
	return frame("Missing themes", rows, w, true, 0, len(rows))
}

// linksBox lists the document's links: their text and where they go.
func (m *model) linksBox() []string {
	rows := make([][]string, len(m.doc.Links))
	for i, l := range m.doc.Links {
		text := strings.TrimSpace(ansi.Cut(m.doc.Plain[l.Line], l.Start, l.End))
		if j := strings.LastIndex(text, " "); j > 0 && strings.Contains(text[j:], strings.TrimLeft(l.Target, "./")) {
			text = text[:j] // glamour prints the URL after the text; the target column shows it
		}
		kind := ""
		if doc.IsExternal(l.Target) {
			kind = "web"
		}
		rows[i] = []string{ansi.Truncate(text, 34, "…"), l.Target, kind}
	}
	title := fmt.Sprintf("Links · %d in %s", len(rows), filepath.Base(m.doc.Path))
	return tableBox(title, []string{"Text", "Target", ""}, rows, m.linkCur, m.overlayHover(), min(m.w-4, 100), max(m.h-10, 3))
}

// lintBox lists the lint issues of the open file.
func (m *model) lintBox() []string {
	rows := make([][]string, len(m.issues))
	for i, is := range m.issues {
		rows[i] = []string{fmt.Sprint(is.Line), is.Rule, is.Text}
	}
	title := fmt.Sprintf("Lint · %d issues in %s", len(rows), filepath.Base(m.doc.Path))
	return tableBox(title, []string{"Line", "Rule", "Finding"}, rows, m.lintCur, m.overlayHover(), min(m.w-4, 110), max(m.h-10, 3))
}
func (m *model) orphanKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "y":
		n := len(m.orphans)
		err := config.RemoveOrphans(m.orphans)
		m.orphans = nil
		if err != nil {
			m.msg = styles.Warning.Wrap("✗ " + err.Error())
		} else {
			m.msg = "✓ " + fmt.Sprintf("removed %d missing theme(s) from your config", n)
		}
		return reloadConfig
	case "n", "esc":
		m.orphans = nil
		m.msg = "kept the missing themes; the default theme is shown"
	}
	return nil
}
