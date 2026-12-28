package main

import (
	"cmp"
	"context"
	"fmt"
	"image/color"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	blist "charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"mcat/internal/config"
	"mcat/internal/doc"
	"mcat/internal/history"
	"mcat/internal/keys"
	"mcat/internal/lru"
	"mcat/internal/theme"
)

const minSideW = 72 // narrower terminals hide the sidebar

// styles is the active theme. It is set at startup and on config reload, never while drawing.
var styles = theme.NewStyles(theme.Builtin["ember"], false, false)

// renderDelay is how long the document waits after the last theme step or resize before it is rendered
// again, so holding a key or dragging a window edge costs one render, not one per event.
const renderDelay = 150 * time.Millisecond

// renderMsg asks for the deferred render. Only the newest one (gen == model.gen) renders; older ones are dropped.
type renderMsg struct{ gen int }

// flashDelay is how long a copied code block stays framed.
const flashDelay = 1500 * time.Millisecond

// flashMsg ends the frame around a copied code block; an older gen is dropped.
type flashMsg struct{ gen int }

func rerender(gen int) tea.Cmd {
	return tick(renderDelay, func(time.Time) tea.Msg { return renderMsg{gen} })
}

// tick starts a timer; tests swap it out so they never wait on the clock.
var tick = tea.Tick

// copyText puts text on the clipboard via OSC 52, which the terminal handles; tests swap it out.
var copyText = tea.SetClipboard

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
	ctxJump
	ctxFilter
	contexts
)

var contextNames = [contexts]string{"FILES", "OUTLINE", "DOC", "FIND", "THEME", "HELP", "LINT", "LINKS", "HEADINGS", "OUTLINE"}

type model struct {
	dialogCache  overlayCache
	orphanPrompt *huh.Confirm
	root         string   // directory being browsed; "" when a single file was given
	pending      string   // file to open once the terminal size is known
	paths        []string // supported files under root; the sidebar shows when there are two or more
	tree         *node
	rows         []*node // visible tree rows, parallel to files.items
	treeW        int     // widest tree label
	docRel       string  // open file relative to root, as in the tree
	files        fileTree
	toc          list
	doc          *doc.Doc
	vp           viewport.Model // the document's scroll position; mark draws the rows itself (docRow)
	w, h         int
	focus        pane
	history      []history.Place // files left by following a link, and the place in each
	link         int             // link picked with [ / ], -1 for none

	find    textinput.Model
	finding bool
	matches doc.Matches
	findJob *findJob
	match   int

	outline  *outlineSearch
	jumping  bool // heading jump list open
	jumpIn   textinput.Model
	jumpHits []int // indexes into doc.headings that match jumpIn, best first
	jumpCur  int

	selA, selB          doc.Pos
	selecting, selected bool
	ptr                 doc.Pos // the screen cell under the mouse pointer (line = y, col = x), for hover
	ptrIn               bool    // the pointer has been seen over the window

	remember    bool           // history.remember: the place is saved on quit
	historyFile string         // where; "" touches nothing (tests)
	opened      string         // the path given on the command line, absolute: the history's key
	resume      *history.Place // where to go when the first file shows, from the history

	copyPopup bool       // a copied code block is confirmed by a popup rather than the status bar
	flash     *doc.Block // the code block just copied, framed until flashMsg{flashGen}
	flashGen  int
	flashNote string // what the popup says
	codeFind  bool   // the matches are code blocks (find c:…), one per block's label row

	msg string // one-off status message

	stale bool            // the document needs rendering again for the current theme or width
	gen   int             // bumped by every render request and every open; a renderMsg for an older gen is dropped
	full  map[string]bool // files over renderLimit the user asked to render anyway (R)
	cache *lru.Cache[docKey, *doc.Doc]
	cfg   int       // config generation, bumped on every apply
	fg    *job      // the render the user is waiting for
	pf    *job      // a prefetch of the hovered file
	shown docKey    // what the document on screen was rendered from, for live reload
	jobs  int       // last job id
	hover string    // file under the cursor, for prefetching
	pgen  int       // bumped when hover changes; a prefetchMsg for an older one is dropped
	cmds  []tea.Cmd // commands started while handling a message, returned by Update

	spin     spinner.Model // turns while the render the user waits for runs
	spinning bool          // its tick is running
	msgGen   int           // bumped with every new message; a msgExpireMsg for an older one is dropped

	page            theme.Page
	terminalBG      color.Color
	bgKnown, bgDark bool                 // the terminal's background, once it has told us
	prof            colorprofile.Profile // the terminal's colours, once Bubble Tea has found out

	keys  keys.KeyMap
	help  help.Model
	sideW int  // minimum sidebar width; it widens to fit file names
	maxW  int  // widest the document's lines get; 0 for the whole pane
	wide  bool // w: maxW set aside for now (not saved)

	blurred bool // the terminal lost focus: focus markers fade

	themes      map[string]theme.Theme
	theme       theme.Theme
	themeName   string
	groups      [3][]string       // theme picker groups: dark, light, custom
	swatches    map[string]string // per theme, built once
	themeFilter themeFilter
	pickGroup   int
	orphans     []config.Orphan // missing themes the config names: asked about, over everything, until answered
	picking     bool            // theme picker open
	pickCur     int
	saved       theme.Theme // theme to return to if the picker is cancelled
	savedName   string
	showHelp    bool
	linting     bool // lint results open
	lintJob     *lintJob
	lintReady   *lintFinished
	listing     bool // link list open
	linkCur     int
	issues      []doc.Issue // of the open file
	lintCur     int
	cfgFile     string           // where remembered settings go; "" for none
	hints       [contexts]string // key hint line per context
	fullHelp    []string         // the ? overlay's lines
	helpFrom    uiContext        // where ? was pressed: its keys come first
	helpView    viewport.Model
	panel       pickerPanel
}

func newModel(root string, files []string, file string, s config.Settings) *model {
	m := &model{root: root, pending: file, paths: files, link: -1, find: textinput.New(), jumpIn: textinput.New(), help: help.New(), spin: spinner.New(spinner.WithSpinner(spinner.Dot)), full: map[string]bool{}, cache: lru.NewWeighted[docKey](docCacheSize, docCacheBytes, (*doc.Doc).RetainedBytes)}
	m.helpView = viewport.New()
	m.find.Prompt = "/ "
	m.find.Placeholder = "Search this document"
	m.jumpIn.Prompt = "# "
	m.jumpIn.Placeholder = "Filter headings"
	m.help.ShortSeparator = "   "
	m.toc = newList("no headings")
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
	m.keys, m.sideW, m.maxW, m.themes, m.copyPopup = s.Keys, s.SidebarWidth, s.MaxWidth, s.Themes, s.CopyPopup
	m.remember, m.historyFile = s.Remember, s.HistoryFile
	m.orphans = s.Orphans
	m.orphanPrompt = nil
	if s.ForgetHistory && m.historyFile != "" { // opted out: nothing is left behind
		if removed, err := history.Forget(m.historyFile); err != nil {
			m.msg = styles.Error.Wrap("✗ couldn't remove the history: " + err.Error())
		} else if removed {
			m.msg = "history off: removed " + config.TildePath(m.historyFile)
		}
	}
	m.swatches, m.groups = map[string]string{}, themeGroups(s.Themes, nil)
	for _, n := range config.ThemeNames(s.Themes) {
		m.swatches[n] = theme.Swatch(s.Themes[n])
	}
	m.setTheme(s.Theme, s.ThemeName)
}

// themeGroups sorts the themes into the picker's groups: dark, light, and your own. monochrome suits
// both of the first two. Themes keep(name) refuses are left out.
func themeGroups(ts map[string]theme.Theme, keep func(string) bool) [3][]string {
	g := [3][]string{{"monochrome"}, {"monochrome"}, nil}
	for _, n := range config.ThemeNames(ts) {
		_, builtIn := theme.Builtin[n]
		switch {
		case keep != nil && !keep(n):
		case !builtIn:
			g[2] = append(g[2], n)
		case n == "monochrome":
		case ts[n].IsLight():
			g[1] = append(g[1], n)
		default:
			g[0] = append(g[0], n)
		}
	}
	return g
}

// setTheme compiles the theme's styles and redraws the panes at once. The document carries theme colours in
// its code boxes and markdown, so it is rendered again after renderDelay. Never called while drawing.
func (m *model) setTheme(t theme.Theme, name string) {
	m.theme, m.themeName = t, name
	m.restyle()
	m.refreshTree()
	m.buildHints()
	m.stale = m.doc != nil
}

// docPad is the room either side of the document: more on a wide terminal, where it reads as a margin.
func (m *model) docPad() int {
	switch {
	case m.w >= 120:
		return 3
	case m.w >= 80:
		return 2
	}
	return 1
}

// basic reports a terminal with 16 colours or fewer, where surfaces are dropped.
func (m *model) basic() bool { return m.prof > colorprofile.NoTTY && m.prof < colorprofile.ANSI256 }

// restyle builds the styles for the theme and what the terminal has told us about itself.
func (m *model) restyle() {
	m.panel = pickerPanel{}
	m.page = m.theme.Page(m.terminalBG, m.basic())
	styles = theme.NewStyles(m.theme, m.page.Background != nil || m.tint(), m.basic())
	m.orphanPrompt = nil
	m.help.Styles = styles.Help
	m.find.SetStyles(styles.Find)
	m.jumpIn.SetStyles(styles.Find)
	if m.picking {
		m.themeFilter.input.SetStyles(styles.Find)
	}
}

// buildHints pre-renders the footer pieces for every context; View only picks one.
func (m *model) buildHints() {
	k := m.keys
	nav := func(desc string) key.Binding {
		return keys.Display(keys.First(k.Nav.Up)+"/"+keys.First(k.Nav.Down), desc)
	}
	sets := [contexts][]key.Binding{
		ctxFiles:   {nav("navigate"), keys.Relabel(k.Nav.Open, "open/toggle"), k.Global.Edit, k.Global.Theme, k.Global.Help},
		ctxOutline: {keys.Display("/", "filter"), nav("navigate"), keys.Relabel(k.Nav.Open, "jump"), k.Panes.Next, k.Global.Theme, k.Global.Help},
		ctxDoc:     {nav("scroll"), keys.Display(keys.First(k.Links.Prev)+"/"+keys.First(k.Links.Next), "link"), k.Links.List, k.Global.Find, k.Global.Help},
		ctxFind:    {keys.Display("enter", "keep"), keys.Display("esc", "clear"), k.Global.NextMatch, k.Global.PrevMatch},
		ctxTheme:   {nav("preview"), keys.Display("/", "filter"), keys.Display(keys.First(k.Picker.PrevGroup)+"/"+keys.First(k.Picker.NextGroup), "dark/light/custom"), keys.Display("enter", "apply"), keys.Display("esc", "cancel")},
		ctxHelp:    {nav("scroll"), keys.Relabel(k.Global.Help, "close"), keys.Display("esc", "close")},
		ctxLint:    {nav("choose"), keys.Display("enter", "jump"), keys.Relabel(k.Global.Edit, "edit here"), keys.Display("esc", "close")},
		ctxLinks:   {nav("choose"), keys.Display("enter", "follow"), keys.Relabel(k.Global.Copy, "copy target"), keys.Display("esc", "close")},
		ctxFilter:  {keys.Display("↑/↓", "preview"), keys.Display("enter", "jump"), keys.Display("esc", "restore")},
		ctxJump:    {keys.Display("type", "filter"), keys.Display("↑/↓", "choose"), keys.Display("enter", "jump"), keys.Display("esc", "close")},
	}
	m.help.SetWidth(max(m.w-1, 0))
	for c, set := range sets {
		m.hints[c] = " " + m.help.ShortHelpView(set)
	}
	m.help.SetWidth(0)
	m.fullHelp = nil // built when ? opens it: it's the slow part, and rarely needed
	if m.showHelp {
		m.refreshHelp()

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
	case m.jumping:
		return ctxJump
	case m.picking:
		return ctxTheme
	case m.outline != nil:
		return ctxFilter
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
	m.files.refresh(m.tree)
	m.rows = m.files.rows
	m.markOpenFile()
}

func (m *model) markOpenFile() {
	m.files.mark = -1
	for i, n := range m.rows {
		if n.path == m.docRel {
			m.files.mark = i
			break
		}
	}
}

// activate opens a file row or toggles a folder row.
func (m *model) activate(i int) {
	n := m.rows[i]
	if n.dir {
		m.files.model.ToggleCurrentNode()
		n.open = n.widget.IsOpen()
		m.refreshTree()
		return
	}
	path := filepath.Join(m.root, filepath.FromSlash(n.path))
	if m.fg != nil && m.fg.key.path == path || m.fg == nil && m.doc != nil && path == m.doc.Path {
		return
	}
	m.open(path, how{remember: true, fromTree: true})
}

// collapse closes the folder under the cursor, or moves to the folder the cursor is in.
func (m *model) collapse() {
	n := m.rows[m.files.cur()]
	if n.dir && n.open {
		m.files.model.CloseCurrentNode()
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

// rect is a pane's area: a header row, then content inset by pad columns on each side (inner).
type rect struct{ x, y, w, h, pad int }

func (r rect) has(x, y int) bool { return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h }
func (r rect) inner() rect {
	return rect{r.x + r.pad, r.y + 1, max(r.w-2*r.pad, 0), max(r.h-2, 0), 0}
}

// layout: in split view, files above contents on the left and the document on the right; otherwise the
// document alone. Below are the status line and the key hints. Hidden panes get an empty rect.
func (m *model) layout() (files, toc, doc rect) {
	bodyH := max(m.h-m.footH(), 3)
	if !m.multi() || m.w < minSideW {
		return rect{}, rect{}, rect{0, 0, m.w, bodyH, m.docPad()}
	}
	sw := m.sideW // wider terminals give the sidebar more room, never the document less than minDocW
	switch {
	case m.w >= 160:
		sw = max(sw, 32)
	case m.w >= 120:
		sw = max(sw, 28)
	}
	sw = min(max(sw, m.treeW+5), m.w/2, m.w-minDocW) // label + cursor gutter + padding + the rule
	// Keep the outline directly below the visible tree, with space to navigate both.
	fh := min(max(m.files.count()+2, 4), max(4, bodyH*3/5), max(4, bodyH-4))
	files = rect{0, 0, sw - 1, fh, sidePad}
	return files, rect{0, fh, sw - 1, bodyH - fh, sidePad}, rect{sw, 0, m.w - sw, bodyH, m.docPad()}
}

// docArea is where the document's lines go: inside its pane, at most maxW wide, centred.
func (m *model) docArea() rect {
	_, _, d := m.layout()
	a := d.inner()
	if m.h >= 24 {
		a.y++
		a.h -= 2
	}
	if m.maxW > 0 && !m.wide && a.w > m.maxW {
		a.x, a.w = a.x+(a.w-m.maxW)/2, m.maxW
	}
	return a
}
func (m *model) viewH() int { return max(m.docArea().h, 1) }

func (m *model) paneAt(x, y int) (pane, bool) {
	f, t, d := m.layout()
	for p, r := range []rect{f, t, d} {
		if r.has(x, y) {
			return pane(p), true
		}
	}
	return 0, false
}

// Init asks the terminal for its background colour, to tint the status bar only when the theme suits it.
// It also starts the live-reload tick.
func (m *model) Init() tea.Cmd { return tea.Batch(tea.RequestBackgroundColor, watch(), m.fade()) }

// msgDelay is how long a status message stays; errors and warnings stay until the next key.
const msgDelay = 4 * time.Second

// msgExpireMsg clears the status message it was started for.
type msgExpireMsg struct{ gen int }

// sticky says the message is an error or a warning, which waits for the reader.
func (m *model) sticky() bool {
	return strings.HasPrefix(m.msg, styles.Error.On) || strings.HasPrefix(m.msg, styles.Warning.On)
}

// fade starts the timer that clears a new message, unless it is sticky.
func (m *model) fade() tea.Cmd {
	m.msgGen++
	if m.msg == "" || m.sticky() {
		return nil
	}
	gen := m.msgGen
	return tick(msgDelay, func(time.Time) tea.Msg { return msgExpireMsg{gen} })
}

// loading is the note for the render the user waits for: the spinner, the file and how long it has taken.
func (m *model) loading() string {
	return styles.Accent.Wrap(m.spin.View()) + " rendering " + filepath.Base(m.fg.key.path) +
		fmt.Sprintf(" · %.1f s", time.Since(m.fg.start).Seconds())
}

// Update handles a message, then starts the deferred render if the document went stale. A new request
// supersedes the pending one, so a burst of theme steps or resizes ends in a single render.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	before := m.msg
	cmd := m.update(msg)
	if m.lintReady != nil && m.context() <= ctxDoc && len(m.orphans) == 0 {
		result := m.lintReady
		m.lintReady = nil
		m.showLint(result.issues, result.err)
	}
	if m.msg != before {
		m.cmds = append(m.cmds, m.fade())
	}
	if m.fg != nil && !m.spinning {
		m.spinning = true
		m.cmds = append(m.cmds, m.spin.Tick)
	}
	if m.stale && m.fg == nil {
		m.stale = false
		if k, err := m.keyFor(m.doc.Path); err == nil && m.cached(k) {
			m.reload() // rendered before for this theme and width: no need to wait
		} else {
			m.gen++
			m.cmds = append(m.cmds, rerender(m.gen))
		}
	}
	m.sizeLists()
	m.watchHover()
	m.markHeading()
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
	case tea.BackgroundColorMsg:
		m.terminalBG = msg.Color
		m.bgKnown, m.bgDark = true, msg.IsDark()
		m.restyle()
		m.buildHints()
	case tea.ColorProfileMsg:
		if msg.Profile != m.prof {
			m.prof = msg.Profile
			m.restyle()
			m.refreshTree()
			m.buildHints()
			m.stale = m.doc != nil // code and markdown surfaces depend on it
		}
	case loadedMsg:
		m.loaded(msg)
	case findFinished:
		if msg.job == m.findJob {
			m.findJob = nil
			m.matches, m.codeFind = msg.matches, msg.code
			if n := m.matches.Count(); n != 0 {
				m.match = m.matches.FirstAtOrAfter(m.top()) % n
				m.reveal(m.matches.Line(m.match))
			}
		}
	case lintFinished:
		if msg.job == m.lintJob {
			m.lintJob = nil
			m.lintReady = &msg
		}
	case watchMsg:
		m.checkDisk()
		m.cmds = append(m.cmds, watch())
	case tea.FocusMsg: // back from the editor or another window: don't wait for the tick
		m.blurred = false
		m.restyle()
		m.checkDisk()
	case tea.BlurMsg:
		m.blurred = true
		m.restyle()
	case flashMsg:
		if msg.gen == m.flashGen {
			m.flash = nil
		}
	case slowMsg:
		if m.fg != nil && m.fg.id == msg.id {
			m.fg.slow = true
		}
	case prefetchMsg:
		m.prefetch(msg)
	case tea.WindowSizeMsg:
		oldW := m.docArea().w
		m.w, m.h = msg.Width, msg.Height
		m.find.SetWidth(max(1, m.w-24))
		m.jumpIn.SetWidth(max(1, m.w-12))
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
			m.closeOutline(false)
			m.focus = docPane // the sidebar went away
		}
	case ConfigReloadedMsg:
		m.apply(msg.settings)
		m.msg = styles.Success.Wrap("✓ ") + "config reloaded"
		if len(msg.warnings) > 0 {
			m.msg = styles.Warning.Wrap("! config: " + strings.Join(msg.warnings, "; "))
		}
	case ConfigSavedMsg:
		m.msg = styles.Success.Wrap("✓ ") + msg.what + " saved to " + config.TildePath(msg.path)
		if msg.err != nil {
			m.msg = styles.Error.Wrap("✗ couldn't save " + msg.what + ": " + msg.err.Error())
		}
	case BrowserOpenedMsg:
		m.msg = "opened " + msg.url
		if msg.err != nil {
			m.msg = styles.Error.Wrap("✗ browser: " + msg.err.Error())
		}
	case FileModifiedMsg:
		switch {
		case msg.err != nil:
			m.msg = styles.Error.Wrap("✗ editor: " + msg.err.Error())
		case m.doc != nil && m.doc.Path == msg.path:
			m.open(msg.path, how{keep: true, then: func() { m.msg = "reloaded " + filepath.Base(msg.path) }})
		}
	case tea.PasteMsg:
		if m.picking && m.themeFilter.typing {
			m.themeFilter.update(msg, m.groups[m.pickGroup])
			m.pickCur = 0
			m.previewPick()
		} else if m.finding || m.jumping || m.outline != nil {
			return m.updateFilter(msg)
		}
	case tea.MouseMsg:
		m.mouse(msg)
	case tea.KeyPressMsg:
		m.flash = nil
		if m.sticky() { // an error or warning stays until the reader does something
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
	default:
		if m.finding || m.jumping || m.outline != nil {
			return m.updateFilter(msg)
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
	m.panel = pickerPanel{}
	if h.remember && m.doc != nil && m.doc.Path != d.Path {
		p := history.PlaceOf(m.doc, m.top())
		p.File = m.doc.Path
		m.history = append(m.history, p)
	}
	top, toc, old := m.top(), m.toc, m.doc
	m.shown = k
	m.clearSearch()
	if m.lintJob != nil {
		m.lintJob.cancel()
	}
	m.lintJob, m.lintReady, m.linting, m.issues = nil, nil, false, nil
	m.doc, m.link, m.selected, m.flash = d, -1, false, nil
	m.scrollTo(0)
	m.toc = newList("no headings")
	labels := make([]string, len(d.Headings))
	for i, h := range d.Headings {
		switch h.Level {
		case 1:
			labels[i] = styles.Section.Wrap(h.Title)
		case 2:
			labels[i] = "  " + styles.Text.Wrap(h.Title)
		default:
			labels[i] = strings.Repeat("  ", max(0, h.Level-2)) + styles.Faint.Wrap("╴ ") + styles.Muted.Wrap(h.Title)
		}
	}
	m.toc.setItems(labels)
	if h.keep { // headings may have changed in an edit, so the list is rebuilt and only the position kept
		m.toc.selectItem(toc.cur())
		if old != nil { // as far below the same heading as before, so an edit above or a new width doesn't move the reader
			top = history.PlaceOf(old, top).Line(d)
		}
		m.scrollTo(top)
		m.search()
	}
	if o := m.outline; o != nil {
		if old != nil && old.Path == d.Path {
			selected := o.rows.cur()
			o.titles = nil
			m.filterOutline()
			o.rows.selectItem(selected)
			if m.jumpIn.Value() != "" {
				m.previewOutline()
			}
		} else {
			m.outline = nil
			m.jumpIn.Blur()
		}
	}
	if m.tree != nil {
		m.docRel = ""
		expanded := false
		if rel, err := filepath.Rel(m.root, d.Path); err == nil {
			m.docRel = filepath.ToSlash(rel)
			if !h.fromTree && !h.keep {
				expanded = m.tree.openTo(m.docRel) // an explicit open reveals its file
			}
		}
		if expanded {
			m.refreshTree()
		} else {
			m.markOpenFile()
		}
		if m.files.mark >= 0 && !h.fromTree && !h.keep {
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

// reload renders the open file again for the current theme and width, keeping the reader's place.
func (m *model) reload() { m.open(m.doc.Path, how{keep: true}) }

// sizeLists fits the sidebar lists to their panes; Update calls it after every message, so View never has to.
func (m *model) sizeLists() {
	f, t, _ := m.layout()
	fi, ti := f.inner(), t.inner()
	m.files.resize(fi.w, fi.h)
	m.toc.resize(ti.w, ti.h)
	if o := m.outline; o != nil {
		o.rows.resize(ti.w, max(1, ti.h-1))
		m.jumpIn.SetWidth(max(1, ti.w-3))
	}
}

// markHeading marks the heading being read, the last one at or above the top line, for the contents
// list and the status bar. Update calls it after every message, so View only reads it.
func (m *model) markHeading() {
	if m.doc != nil {
		m.toc.mark = sort.Search(len(m.doc.Headings), func(i int) bool { return m.doc.Headings[i].Line > m.top() }) - 1
	}
}

// top is the first visible document line.
func (m *model) top() int { return m.vp.YOffset() }

// scrollTo puts line t at the top; the viewport keeps it in range.
func (m *model) scrollTo(t int) {
	m.fitViewport()
	m.vp.SetYOffset(t)
}

// fitViewport sizes the viewport to the document's area and length.
func (m *model) fitViewport() {
	m.vp.SetWidth(m.docArea().w)
	m.vp.SetHeight(m.viewH())
	if n := len(m.doc.Lines); m.vp.TotalLineCount() != n {
		m.vp.SetContentLines(make([]string, n)) // only the length matters: docRow draws the lines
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
		m.msg = "can't open " + file + ": unsupported file type"
	default:
		m.open(file, how{remember: true, then: func() { m.jump(anchor) }})
	}
}

// jump scrolls to the heading with this anchor, if any.
func (m *model) jump(anchor string) {
	if anchor == "" {
		return
	}
	titles := make([]string, len(m.doc.Headings))
	for i, h := range m.doc.Headings {
		titles[i] = h.Title
	}
	for i, a := range doc.Anchors(titles) {
		if a == strings.ToLower(anchor) {
			m.scrollTo(m.doc.Headings[i].Line)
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
	m.open(last.File, how{then: func() { m.scrollTo(last.Line(m.doc)) }})
}

// codeQuery is a find for code blocks: c: or code:, then a pattern (see doc.findCode).
var codeQuery = regexp.MustCompile(`^(?i)(c|code):(.*)$`)

type findJob struct {
	cancel context.CancelFunc
	run    tea.Cmd
}

type findFinished struct {
	job     *findJob
	matches doc.Matches
	code    bool
}

func (m *model) clearSearch() {
	if m.findJob != nil {
		m.findJob.cancel()
		m.findJob = nil
	}
	m.matches, m.codeFind = doc.Matches{}, false
}

func (m *model) search() {
	m.clearSearch()
	d, q := m.doc, m.find.Value()
	if d == nil || q == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &findJob{cancel: cancel}
	j.run = func() tea.Msg {
		defer cancel()
		if c := codeQuery.FindStringSubmatch(q); c != nil {
			return findFinished{j, d.SearchCode(ctx, c[2]), true}
		}
		return findFinished{j, d.Search(ctx, q), false}
	}
	m.findJob = j
	m.cmds = append(m.cmds, j.run)
}

func (m *model) step(d int) {
	if n := m.matches.Count(); n > 0 {
		m.match = (m.match + d + n) % n
		m.reveal(m.matches.Line(m.match))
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
	case m.outline != nil:
		return m.outlineKey(k)
	case m.jumping:
		return m.jumpKey(k)
	case m.finding: // the find box takes typed text, so only esc and enter are special here
		switch k.String() {
		case "esc":
			m.finding = false
			m.clearSearch()
			m.find.SetValue("")
			return nil
		case "enter":
			m.finding = false
			return nil
		}
		return m.updateFilter(k)
	}
	m.msg = ""
	switch {
	case key.Matches(k, g.Quit):
		return tea.Quit
	case key.Matches(k, g.Help):
		m.showHelp, m.helpFrom = true, m.context()
		m.helpView.GotoTop()
		m.refreshHelp()
	case key.Matches(k, g.Theme):
		m.themeFilter = newThemeFilter()
		m.picking, m.saved, m.savedName = true, m.theme, m.themeName
		m.pickGroup, m.pickCur = 0, 0
		for g := len(m.groups) - 1; g >= 0; g-- { // start on the current theme's group
			if i := slices.Index(m.groups[g], m.themeName); i >= 0 {
				m.pickGroup, m.pickCur = g, i
			}
		}
	case key.Matches(k, g.Edit):
		return edit(m.doc.Path, 0)
	case key.Matches(k, g.Copy):
		m.copyOnScreen()
	case key.Matches(k, g.Wide):
		m.toggleWidth()
	case key.Matches(k, g.Lint):
		m.runLint()
	case key.Matches(k, g.Render):
		m.renderAnyway()
	case m.focus == tocPane && k.String() == "/":
		return m.openOutline()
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
	case key.Matches(k, m.keys.Heads.Jump):
		return m.openJump()
	case key.Matches(k, m.keys.Heads.Next):
		m.stepHeading(1)
	case key.Matches(k, m.keys.Heads.Prev):
		m.stepHeading(-1)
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
		m.clearSearch()
		m.selected, m.link = false, -1
		m.find.SetValue("")
	case m.focus == filesPane && key.Matches(k, m.keys.Nav.Collapse):
		m.collapse()
	case m.focus == filesPane:
		before := m.files.cur()
		n := m.keys.Nav
		open := key.Matches(k, n.Open)
		switch {
		case key.Matches(k, n.Up):
			m.files.selectItem(before - 1)
		case key.Matches(k, n.Down):
			m.files.selectItem(before + 1)
		case key.Matches(k, n.Top):
			m.files.selectItem(0)
		case key.Matches(k, n.Bottom):
			m.files.selectItem(m.files.count() - 1)
		case key.Matches(k, n.PageUp):
			m.files.page(-1)
		case key.Matches(k, n.PageDown):
			m.files.page(1)
		}
		if open || (before != m.files.cur() && !m.rows[m.files.cur()].dir) {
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
		m.helpView.ScrollUp(1)
	case key.Matches(k, n.Down):
		m.helpView.ScrollDown(1)
	case key.Matches(k, n.PageUp):
		m.helpView.ScrollUp(h)
	case key.Matches(k, n.PageDown):
		m.helpView.ScrollDown(h)
	case key.Matches(k, n.Top):
		m.helpView.GotoTop()
	case key.Matches(k, n.Bottom):
		m.helpView.GotoBottom()
	}
}

func (m *model) refreshHelp() {
	m.fullHelp = m.helpLines(m.helpW())
	m.helpView.SetWidth(m.helpW())
	m.helpView.SetHeight(min(len(m.fullHelp), m.helpH()))
	m.helpView.SetContentLines(m.fullHelp)
}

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
	case k.String() == "shift+right":
		m.panel.detailOffset = min(m.panel.detailOffset+1, m.panel.detailMax)
	case k.String() == "shift+left":
		m.panel.detailOffset = max(m.panel.detailOffset-1, 0)
	case key.Matches(k, n.Up):
		m.linkCur = max(m.linkCur-1, 0)
	case key.Matches(k, n.Down):
		m.linkCur = min(m.linkCur+1, len(m.doc.Links)-1)
	case key.Matches(k, g.Copy):
		target := m.doc.Links[m.linkCur].Target
		m.msg = "copied destination"
		m.cmds = append(m.cmds, copyText(target))
		return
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

// outlineSearch keeps a temporary results list while the original contents cursor stays in place.
type outlineSearch struct {
	rows   list
	hits   []int
	titles []string
	origin history.Place
}

func (m *model) openOutline() tea.Cmd {
	o := &outlineSearch{rows: newList("No matching headings"), origin: history.PlaceOf(m.doc, m.top())}

	m.outline = o
	m.jumpIn.SetValue("")
	m.filterOutline()
	return m.jumpIn.Focus()
}

func (m *model) filterOutline() {
	o := m.outline
	if o.titles == nil {
		for _, h := range m.doc.Headings {
			o.titles = append(o.titles, h.Title)
		}
	}
	o.hits = nil
	query := strings.TrimSpace(m.jumpIn.Value())
	labels := make([]string, 0, len(m.doc.Headings))
	add := func(i int) {
		o.hits = append(o.hits, i)
		labels = append(labels, string(m.toc.bl.Items()[i].(listItem)))
	}
	if query == "" {
		for i := range m.doc.Headings {
			add(i)
		}
	} else {
		for _, match := range blist.DefaultFilter(query, o.titles) {
			add(match.Index)
		}
	}
	o.rows.setItems(labels)
	o.rows.selectItem(0)
	if query == "" || len(labels) == 0 {
		if query == "" {
			o.rows.selectItem(m.toc.cur())
		}
		m.scrollTo(o.origin.Line(m.doc))
	} else {
		m.previewOutline()
	}
}

func (m *model) previewOutline() {
	o := m.outline
	if i := o.rows.cur(); i >= 0 && i < len(o.hits) {
		m.scrollTo(m.doc.Headings[o.hits[i]].Line)
	}
}

func (m *model) closeOutline(commit bool) {
	o := m.outline
	if o == nil {
		return
	}
	if i := o.rows.cur(); commit && i >= 0 && i < len(o.hits) {
		m.toc.selectItem(o.hits[i])
		m.previewOutline()
	} else {
		m.scrollTo(o.origin.Line(m.doc))
	}
	m.outline = nil
	m.jumpIn.Blur()
}

func (m *model) outlineKey(k tea.KeyMsg) tea.Cmd {
	rows := &m.outline.rows
	switch k.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc":
		m.closeOutline(false)
	case "enter":
		m.closeOutline(true)
	case "up":
		rows.bl.CursorUp()
		m.previewOutline()
	case "down":
		rows.bl.CursorDown()
		m.previewOutline()
	case "pgup":
		rows.bl.PrevPage()
		m.previewOutline()
	case "pgdown":
		rows.bl.NextPage()
		m.previewOutline()
	default:
		return m.updateFilter(k)
	}
	return nil
}

// openJump lists the document's headings to filter and jump to, starting on the one being read.
func (m *model) openJump() tea.Cmd {
	if len(m.doc.Headings) == 0 {
		m.msg = "no headings in this file"
		return nil
	}
	m.markHeading() // cheap, and right even if top moved outside Update
	m.jumping = true
	m.jumpIn.SetWidth(max(1, m.w-12))
	m.jumpIn.SetValue("")
	m.filterJump()
	m.jumpCur = max(m.toc.mark, 0)
	return m.jumpIn.Focus()
}

// filterJump keeps the headings whose title holds the typed text, ignoring case: titles that start with it
// first, then the rest, each in document order. Substrings only, so a hit is always readable in the title.
func (m *model) filterJump() {
	m.panel = pickerPanel{}
	q := strings.ToLower(strings.TrimSpace(m.jumpIn.Value()))
	var prefix, inside []int
	for i, h := range m.doc.Headings {
		switch t := strings.ToLower(h.Title); {
		case strings.HasPrefix(t, q):
			prefix = append(prefix, i)
		case strings.Contains(t, q):
			inside = append(inside, i)
		}
	}
	m.jumpHits, m.jumpCur = append(prefix, inside...), 0
}

// jumpKey drives the heading list. Letters go to the filter, so only the arrows move the cursor.
func (m *model) jumpKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		m.jumping = false
	case "enter":
		m.jumping = false
		if len(m.jumpHits) > 0 {
			m.scrollTo(m.doc.Headings[m.jumpHits[m.jumpCur]].Line)
		}
	case "up":
		m.jumpCur = max(m.jumpCur-1, 0)
	case "down":
		m.jumpCur = max(min(m.jumpCur+1, len(m.jumpHits)-1), 0)
	default:
		return m.updateFilter(k)
	}
	return nil
}

// updateFilter forwards typing, paste and cursor messages to the active field.
func (m *model) updateFilter(msg tea.Msg) tea.Cmd {
	input, changed := &m.find, m.search
	if m.outline != nil {
		input, changed = &m.jumpIn, m.filterOutline
	} else if m.jumping {
		input, changed = &m.jumpIn, m.filterJump
	}
	before := input.Value()
	var cmd tea.Cmd
	*input, cmd = input.Update(msg)
	if before != input.Value() {
		changed()
	}
	return cmd
}

// stepHeading scrolls to the next heading below the top line, or the last one above it.
func (m *model) stepHeading(d int) {
	hs, top := m.doc.Headings, m.top()
	i := sort.Search(len(hs), func(i int) bool { return hs[i].Line >= top }) // first heading at or below the top
	if d > 0 && i < len(hs) && hs[i].Line == top {
		i++
	} else if d < 0 {
		i--
	}
	if i >= 0 && i < len(hs) {
		m.scrollTo(hs[i].Line)
	}
	if m.top() == top { // none that way, or the end of the document is already in view
		m.msg = "no next heading"
		if d < 0 {
			m.msg = "no previous heading"
		}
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

type lintJob struct {
	cancel context.CancelFunc
	run    tea.Cmd
}

type lintFinished struct {
	job    *lintJob
	issues []doc.Issue
	err    error
}

func (m *model) runLint() {
	if m.lintJob != nil {
		return
	}
	if !doc.IsMarkdown(m.doc.Path) {
		m.msg = "lint: only markdown files can be linted"
		return
	}
	path := m.doc.Path
	ctx, cancel := context.WithCancel(context.Background())
	j := &lintJob{cancel: cancel}
	j.run = func() tea.Msg {
		defer cancel()
		issues, err := doc.LintContext(ctx, path)
		return lintFinished{j, issues, err}
	}
	m.lintJob = j
	m.msg = "lint: checking…"
	m.cmds = append(m.cmds, j.run)
}

func (m *model) showLint(issues []doc.Issue, err error) {
	m.panel = pickerPanel{}
	switch {
	case err != nil:
		m.msg = "lint: " + err.Error()
	case len(issues) == 0:
		m.msg = "lint: no issues ✓"
	default:
		m.msg = ""
		m.issues, m.lintCur, m.linting = issues, 0, true
	}
}

// lintKey drives the lint list: enter shows the issue in the document, e opens the editor on its line.
func (m *model) lintKey(k tea.KeyMsg) tea.Cmd {
	n, g := m.keys.Nav, m.keys.Global
	switch {
	case k.String() == "shift+right":
		m.panel.detailOffset = min(m.panel.detailOffset+1, m.panel.detailMax)
	case k.String() == "shift+left":
		m.panel.detailOffset = max(m.panel.detailOffset-1, 0)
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
	previous := m.themeFilter.input.Value()
	if m.themeFilter.handle(k, m.groups[m.pickGroup]) {
		if previous != m.themeFilter.input.Value() {
			m.pickCur = 0
			m.previewPick()
		}
		return
	}
	list := m.themeFilter.names(m.groups[m.pickGroup])
	switch {
	case key.Matches(k, p.NextGroup, p.PrevGroup):
		d := 1
		if key.Matches(k, p.PrevGroup) {
			d = -1
		}
		m.selectPickGroup((m.pickGroup + d + len(m.groups)) % len(m.groups))
	case key.Matches(k, n.Up, n.Down) && len(list) > 0:
		d := 1
		if key.Matches(k, n.Up) {
			d = -1
		}
		m.pickCur = (m.pickCur + d + len(list)) % len(list)
		m.previewPick()
	case key.Matches(k, n.Open) || k.String() == "enter":
		m.applyPick()
	case key.Matches(k, m.keys.Global.Clear, m.keys.Global.Theme) || k.String() == "esc":
		m.cancelPick()
	}
}

func (m *model) applyPick() {
	list := m.themeFilter.names(m.groups[m.pickGroup])
	if len(list) == 0 {
		return
	}
	m.picking = false
	m.msg = "theme: " + m.themeName
	if path, name := m.cfgFile, m.themeName; path != "" && name != m.savedName { // remembered for next time
		m.cmds = append(m.cmds, func() tea.Msg {
			return ConfigSavedMsg{"theme " + name, path, config.Set(path, []string{"theme", "name"}, name)}
		})
	}
}

func (m *model) cancelPick() {
	m.picking = false
	if m.themeName != m.savedName {
		m.setTheme(m.saved, m.savedName)
	}
}

func (m *model) selectPickGroup(g int) {
	m.pickGroup = g
	m.themeFilter.apply(m.groups[g])
	m.pickCur = max(slices.Index(m.themeFilter.names(m.groups[g]), m.themeName), 0)
	m.previewPick()
}

// previewPick applies the theme under the picker's cursor, if its group has any.
func (m *model) previewPick() {
	if list := m.themeFilter.names(m.groups[m.pickGroup]); len(list) > 0 && list[m.pickCur] != m.themeName {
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

func (m *model) mouse(msg tea.MouseMsg) {
	e := msg.Mouse()
	_, press := msg.(tea.MouseClickMsg)
	_, motion := msg.(tea.MouseMotionMsg)
	_, release := msg.(tea.MouseReleaseMsg)
	_, wheel := msg.(tea.MouseWheelMsg)
	if m.doc == nil {
		return
	}
	m.ptr, m.ptrIn = doc.Pos{Line: e.Y, Col: e.X}, true // View draws hover from it
	if n, cur := m.overlayRows(); cur != nil {          // a click on a table overlay's row picks it, like enter
		if wheel && (e.Button == tea.MouseWheelUp || e.Button == tea.MouseWheelDown) && m.panelBounds(n).has(e.X, e.Y) && n > 0 {
			d := 1
			if e.Button == tea.MouseWheelUp {
				d = -1
			}
			*cur = max(0, min(n-1, *cur+d))
		}
		if i := m.overlayRow(n, *cur, e.X, e.Y); press && e.Button == tea.MouseLeft && i >= 0 {
			*cur = i
			m.cmds = append(m.cmds, m.key(tea.KeyPressMsg{Code: tea.KeyEnter}))
		}
		return
	}
	if m.showHelp && wheel {
		if e.Button == tea.MouseWheelUp {
			m.helpView.ScrollUp(3)
		} else if e.Button == tea.MouseWheelDown {
			m.helpView.ScrollDown(3)
		}
		return
	}
	if m.picking {
		f := &m.themeFilter
		if press && e.Button == tea.MouseLeft && f.layers != nil {
			id := f.layers.Hit(e.X-f.x, e.Y-f.y).ID()
			kind, value, _ := strings.Cut(id, "/")
			switch kind {
			case "action":
				if value == "apply" {
					m.applyPick()
				} else if value == "cancel" {
					m.cancelPick()
				}
			case "group":
				if g, err := strconv.Atoi(value); err == nil && g >= 0 && g < len(m.groups) {
					m.selectPickGroup(g)
				}
			case "theme":
				if i := slices.Index(f.names(m.groups[m.pickGroup]), value); i >= 0 {
					m.pickCur = i
					m.previewPick()
				}
			}
		}
		return
	}
	if m.showHelp || len(m.orphans) > 0 { // keyboard driven; a click closes help
		if press && e.Button == tea.MouseLeft {
			m.showHelp = false
		}
		return
	}
	f, t, _ := m.layout()
	fi, ti, di := f.inner(), t.inner(), m.docArea()
	p, inPane := m.paneAt(e.X, e.Y)
	if o := m.outline; o != nil {
		if p == tocPane && inPane {
			i := o.rows.at(e.Y - ti.y - 1)
			switch {
			case wheel:
				if e.Button == tea.MouseWheelUp {
					o.rows.bl.CursorUp()
				} else if e.Button == tea.MouseWheelDown {
					o.rows.bl.CursorDown()
				}
				m.previewOutline()
			case press && e.Button == tea.MouseLeft && i >= 0:
				o.rows.selectItem(i)
				m.closeOutline(true)
			}
			return
		}
		if !press {
			return
		}
		m.closeOutline(false)
	}
	switch {
	case !inPane && !m.selecting:
		return

	case wheel && (e.Button == tea.MouseWheelUp || e.Button == tea.MouseWheelDown):
		d := 3
		if e.Button == tea.MouseWheelUp {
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

	case press && e.Button == tea.MouseLeft:
		m.focus, m.msg = p, ""
		switch {
		case p == filesPane && fi.has(e.X, e.Y) && m.files.at(e.Y-fi.y) >= 0:
			m.files.selectItem(m.files.at(e.Y - fi.y))
			m.activate(m.files.cur())
		case p == tocPane && ti.has(e.X, e.Y):
			m.previewContentsRow(e.Y - ti.y)
		case p == docPane && di.has(e.X, e.Y):
			at := doc.Pos{Line: m.top() + e.Y - di.y, Col: e.X - di.x}
			if e.Mod.Contains(tea.ModCtrl) {
				if l := m.doc.LinkAt(at); l != nil {
					m.follow(l.Target)
				}
				return
			}
			m.selA, m.selB, m.selecting, m.selected = at, at, true, false
		}

	case motion && m.selecting:
		if e.Y < di.y { // dragging past an edge scrolls
			m.scrollTo(m.top() - 1)
		} else if e.Y >= di.y+di.h {
			m.scrollTo(m.top() + 1)
		}
		y := max(min(e.Y-di.y, di.h-1), 0)
		m.selB = doc.Pos{Line: m.top() + y, Col: max(min(e.X-di.x, di.w-1), 0)}
		m.selected = m.selB != m.selA

	case release && m.selecting:
		m.selecting = false
		if m.selected {
			text := m.doc.Text(m.selA, m.selB)
			m.cmds = append(m.cmds, copyText(text))
			m.msg = fmt.Sprintf("copied %d characters", utf8.RuneCountInString(text))
		} else if i := slices.IndexFunc(m.doc.Blocks, func(b doc.Block) bool { return b.From == m.selA.Line }); i >= 0 {
			m.copyBlock(m.doc.Blocks[i]) // a click on a code block's label row
		} else if l := m.doc.LinkAt(m.selA); l != nil { // a click without a drag follows a link, like a browser
			m.follow(l.Target)
		}
	}
}

// previewContentsRow resolves a pointer row on the current page of headings.
func (m *model) previewContentsRow(row int) {
	if i := m.toc.at(row); i >= 0 {
		m.focus = tocPane
		m.toc.selectItem(i)
		m.scrollTo(m.doc.Headings[i].Line)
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
			marks = append(marks, mark{from, to, styles.Doc.Selection.On, styles.Doc.Selection.Off})
		}
	}
	at, onDoc := m.pointerAt()
	if l := m.doc.LinkAt(at); onDoc && at.Line == i && l != nil { // the link under the pointer
		marks = append(marks, mark{l.Start, l.End, underline.On, underline.Off})
	}
	if b := m.flash; b != nil && i >= b.From && i < b.To { // the copied block, whole
		marks = append(marks, mark{b.Col, b.Col + b.Width, styles.Doc.Selection.On, styles.Doc.Selection.Off})
	}
	if m.link >= 0 && m.doc.Links[m.link].Line == i {
		l := m.doc.Links[m.link]
		marks = append(marks, mark{l.Start, l.End, styles.Doc.Link.On, styles.Doc.Link.Off})
	}
	m.matches.EachAt(i, func(j int, span doc.Span) {
		st := styles.Doc.Match
		if j == m.match {
			st = styles.Doc.Current
		}
		marks = append(marks, mark{span.Start, span.End, st.On, st.Off})
	})
	slices.SortStableFunc(marks, func(a, b mark) int { return cmp.Compare(a.from, b.from) })
	row := pad(paint(m.doc.Lines[i], marks)+theme.Reset, w)
	if m.flash != nil {
		row = m.frame(row, i, w)
	}
	if onDoc && at.Line == i { // a code block's label row under the pointer offers the click
		for _, b := range m.doc.Blocks {
			if note := " click to copy "; b.From == i && b.Width > len(note)+12 && b.Col+b.Width <= w {
				row = splice(row, b.Col+b.Width-len(note)-1, styles.Faint.Wrap(note))
			}
		}
	}
	return row
}

// pointerAt is the document position under the mouse pointer, and whether it is over the document.
func (m *model) pointerAt() (doc.Pos, bool) {
	da := m.docArea()
	if !m.ptrIn || !da.has(m.ptr.Col, m.ptr.Line) {
		return doc.Pos{Line: -1, Col: -1}, false
	}
	return doc.Pos{Line: m.top() + m.ptr.Line - da.y, Col: m.ptr.Col - da.x}, true
}

// frame draws an accent border around the copied code block over row i, without moving anything: the
// sides over the box's rail and its last padding cell, the top and bottom on the blank rows around it.
func (m *model) frame(row string, i, w int) string {
	b, e := m.flash, styles.Overlay.Edge
	switch right := b.Col + b.Width - 1; {
	case i >= b.From && i < b.To:
		row = splice(row, b.Col, e.Wrap("│"))
		if right < w {
			row = splice(row, right, e.Wrap("│"))
		}
	case (i == b.From-1 || i == b.To) && strings.TrimSpace(m.doc.Plain[i]) == "":
		l, r := "╭", "╮"
		if i == b.To {
			l, r = "╰", "╯"
		}
		row = ansi.Truncate(splice(row, b.Col, e.Wrap(l+strings.Repeat("─", max(b.Width-2, 0))+r)), w, "")
	}
	return row
}

// splice sets s over line at cell x, keeping the styling on both sides.
func splice(line string, x int, s string) string {
	return ansi.Truncate(line, x, "") + theme.Reset + s + ansi.TruncateLeft(line, x+ansi.StringWidth(s), "")
}

// toggleWidth sets the reading width aside, or brings it back. The document renders again for the new width.
func (m *model) toggleWidth() {
	if m.maxW == 0 {
		m.msg = "no reading width set (max width in the settings)"
		return
	}
	m.wide, m.stale = !m.wide, m.doc != nil
	m.msg = fmt.Sprintf("reading width %d", m.maxW)
	if m.wide {
		m.msg = "full width"
	}
}

// overlayRows is the open table overlay's row count and its cursor, or nil when none is open.
func (m *model) overlayRows() (int, *int) {
	switch {
	case m.listing:
		return len(m.doc.Links), &m.linkCur
	case m.linting:
		return len(m.issues), &m.lintCur
	case m.jumping:
		return len(m.jumpHits), &m.jumpCur
	}
	return 0, nil
}

func (m *model) panelWidth() int {
	switch {
	case m.linting:
		return min(m.w-4, 110)
	case m.jumping:
		return min(m.w-4, 80)
	default:
		return min(m.w-4, 100)
	}
}

func (m *model) detailHeight() int {
	if m.linting && m.h >= 14 {
		return min(6, max(3, m.h/6))
	}
	if m.listing && m.h >= 18 {
		return 2
	}
	return 0
}

func (m *model) panelBounds(n int) rect {
	_, _, d := m.layout()
	w := m.panelWidth()
	h := min(n, max(m.h-8-m.detailHeight(), 1)) + 6 + m.detailHeight()
	return rect{x: (m.w - w) / 2, y: max((d.y+d.h-h)/2, 0), w: w, h: h}
}

func (m *model) overlayRow(n, cur, x, y int) int {
	b := m.panelBounds(n)
	height := b.h - 6 - m.detailHeight()
	top := max(min(cur-height/2, n-height), 0)
	row := y - b.y - 4
	if x >= b.x+3 && x < b.x+b.w-3 && row >= 0 && row < height {
		return top + row
	}
	return -1
}

// underline marks the link under the mouse pointer.
var underline = theme.SGR{On: "\x1b[4m", Off: "\x1b[24m"}

// copyOnScreen copies the first code block at least partly on screen.
// After a code find (c:…) it copies the current match instead.
func (m *model) copyOnScreen() {
	if m.codeFind && m.matches.Count() > 0 {
		at := m.matches.Line(m.match)
		if i := slices.IndexFunc(m.doc.Blocks, func(b doc.Block) bool { return b.From == at }); i >= 0 {
			m.copyBlock(m.doc.Blocks[i])
			return
		}
	}
	for _, b := range m.doc.Blocks {
		if b.To > m.top() && b.From < m.top()+m.viewH() {
			m.copyBlock(b)
			return
		}
	}
	m.msg = "no code block on screen"
}

// copyBlock puts a code block's source on the clipboard and frames the block for a moment, with a popup or,
// when that is turned off, a status message saying so.
func (m *model) copyBlock(b doc.Block) {
	m.cmds = append(m.cmds, copyText(b.Code))
	n, unit := strings.Count(strings.TrimSuffix(b.Code, "\n"), "\n")+1, "lines"
	if n == 1 {
		unit = "line"
	}
	m.flash, m.flashNote = &b, fmt.Sprintf("%s block · %d %s", b.Lang, n, unit)
	if !m.copyPopup {
		m.msg = fmt.Sprintf("copied %s block, %d %s", b.Lang, n, unit)
	}
	m.flashGen++
	gen := m.flashGen
	m.cmds = append(m.cmds, tick(flashDelay, func(time.Time) tea.Msg { return flashMsg{gen} }))
}

func (m *model) title() string {
	if rel, err := filepath.Rel(m.root, m.doc.Path); m.root != "" && err == nil {
		return rel
	}
	return filepath.Base(m.doc.Path)
}

// View is the screen for Bubble Tea: the alternate screen, with mouse clicks and drags reported.
func (m *model) View() tea.View {
	v := tea.NewView(m.page.Paint(m.view(), m.w))
	if m.doc != nil {
		v.WindowTitle = "mcat · " + strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, ansi.Strip(filepath.Base(m.doc.Path)))
	}
	if m.fg != nil && m.fg.slow {
		v.ProgressBar = tea.NewProgressBar(tea.ProgressBarIndeterminate, 0)
	}
	v.AltScreen = true
	v.MouseMode = tea.MouseModeAllMotion // motion without a button too, for hover
	v.ReportFocus = true                 // FocusMsg checks the file for changes at once
	return v
}

// orphanKey answers the missing-themes question: y removes them from the config files (and deletes
// broken theme files), then reads the config again; n or esc leaves them for next time.
func (m *model) missingThemePrompt() *huh.Confirm {
	if m.orphanPrompt == nil {
		m.orphanPrompt = decision("Remove", "Keep", false, styles)
	}
	return m.orphanPrompt
}
func (m *model) orphanKey(k tea.KeyMsg) tea.Cmd {
	switch decisionKey(m.missingThemePrompt(), k, "y", "n") {
	case "y":
		n := len(m.orphans)
		err := config.RemoveOrphans(m.orphans)
		m.orphans = nil
		if err != nil {
			m.msg = styles.Error.Wrap("✗ " + err.Error())
		} else {
			m.msg = styles.Success.Wrap("✓ ") + fmt.Sprintf("removed %d missing theme(s) from your config", n)
		}
		return reloadConfig
	case "n", "esc":
		m.orphans = nil
		m.msg = "kept the missing themes; the default theme is shown"
	}
	return nil
}
