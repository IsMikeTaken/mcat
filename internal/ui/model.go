package ui

import (
	"context"
	"image/color"
	"path/filepath"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/doc"
	"github.com/IsMikeTaken/mcat/internal/history"
	"github.com/IsMikeTaken/mcat/internal/keys"
	"github.com/IsMikeTaken/mcat/internal/lru"
	"github.com/IsMikeTaken/mcat/internal/theme"
)

// styles is the active theme. It is set at startup and on config reload, never while drawing.
var styles = theme.NewStyles(theme.Builtin["ember"], false, false)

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
	ctxAsk
	ctxChoose
	contexts
)

var contextNames = [contexts]string{"FILES", "OUTLINE", "DOC", "FIND", "THEME", "HELP", "LINT", "LINKS", "HEADINGS", "OUTLINE", "INPUT", "SELECT"}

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
	vp           viewport.Model // the document's scroll position; mcat draws the rows itself (docRow)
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

	rules    []config.Rule       // files: in the config
	numbers  bool                // line numbers beside code and data
	views    map[string]doc.View // how a file is read, where that was changed this session
	widths   map[string]int      // a file's max_width, where that was changed this session
	ruleW    int                 // the open file's own max_width, -1 for none
	xoff     int                 // how far a wide document is moved sideways
	asking   *prompt             // a line number or a filter being typed
	sidebar  string              // the config's: left, right or tabs
	tab      pane                // the sidebar pane shown when they are tabbed
	hideSide bool                // the sidebar was closed
	drawer   bool                // on a narrow terminal the sidebar is open over the document
	sideSet  int                 // the sidebar's width as resized, 0 to choose it
	dragging bool                // its edge is being dragged
	zoomed   *zoomed             // set while one block is focused

	chooser    *chooser               // the list open over the screen: quick open, a path, search, bookmarks
	quick      func(string, []string) // gives the quick open its files once they are listed
	found      func(grepMsg)          // gives the folder search its results
	lastSearch *chooser               // kept, so its results can be returned to
	grep       context.CancelFunc     // stops a running folder search
	fromSearch bool                   // the file shown was opened from the search: back returns there
	ahead      []history.Place        // places left by going back
	marksFile  string                 // where bookmarks are kept; "" keeps none
	browsing   browse                 // what a folder listing leaves out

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
	m := &model{root: root, pending: file, paths: files, link: -1, find: textinput.New(), jumpIn: textinput.New(), help: help.New(), spin: spinner.New(spinner.WithSpinner(spinner.Dot)), full: map[string]bool{}, views: map[string]doc.View{}, widths: map[string]int{}, ruleW: -1, cache: lru.NewWeighted[docKey](docCacheSize, docCacheBytes, (*doc.Doc).RetainedBytes)}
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
	m.rules, m.numbers = s.Rules, s.LineNumbers
	m.marksFile, m.browsing, m.sidebar = s.BookmarksFile, browse{s.Hidden, s.Ignore}, s.Sidebar
	if m.doc != nil {
		m.ruleW = m.ruleWidth(m.doc.Path)
	}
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

// setTheme compiles the theme's styles and redraws the panes at once. The document carries theme colours in
// its code boxes and markdown, so it is rendered again after renderDelay. Never called while drawing.
func (m *model) setTheme(t theme.Theme, name string) {
	m.theme, m.themeName = t, name
	m.restyle()
	m.refreshTree()
	m.buildHints()
	m.stale = m.doc != nil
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

func (m *model) context() uiContext {
	switch {
	case m.asking != nil:
		return ctxAsk
	case m.chooser != nil:
		return ctxChoose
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

// Init asks the terminal for its background colour, to tint the status bar only when the theme suits it.
// It also starts the live-reload tick.
func (m *model) Init() tea.Cmd { return tea.Batch(tea.RequestBackgroundColor, watch(), m.fade()) }
