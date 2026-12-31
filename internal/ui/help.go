package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/keys"
)

// section is one place in mcat and the keys that work there, as the ? screen lists them.
type section struct {
	name string
	ctx  uiContext // the context it belongs to; -1 for sections that aren't one (everywhere, mouse)
	keys []key.Binding
}

// as is b described for one section, still showing all of b's keys.
func as(b key.Binding, desc string) key.Binding {
	return key.NewBinding(key.WithKeys(b.Keys()...), key.WithHelp(b.Help().Key, desc))
}

// sections lists every key by where it works, with descriptions for that place. Built from the
// user's bindings, so rebound keys show as they are. Each direction gets its own row, so a section
// stays narrow enough to sit beside others.
func sections(k keys.KeyMap) []section {
	n, g, l, p, r := k.Nav, k.Global, k.Links, k.Panes, k.Read
	moves := func(up, down string) []key.Binding {
		return []key.Binding{as(n.Up, up), as(n.Down, down), as(n.PageUp, "page up"), as(n.PageDown, "page down"),
			as(n.Top, "to the top"), as(n.Bottom, "to the bottom")}
	}
	return []section{
		{"Everywhere", -1, []key.Binding{
			as(p.Next, "next pane"),
			as(p.Prev, "previous pane"),
			keys.Display(p.Files.Help().Key+" "+p.Contents.Help().Key+" "+p.Document.Help().Key, "files, contents, document"),
			as(g.Find, "find in the file"),
			as(l.Next, "pick the next link"),
			as(l.Prev, "pick the previous link"),
			as(l.List, "list every link"),
			as(k.Heads.Jump, "jump to a heading"),
			as(k.Heads.Next, "next heading"),
			as(k.Heads.Prev, "previous heading"),
			as(g.Back, "back to the last file"),
			as(g.Lint, "lint the file"),
			as(g.Edit, "edit it, or open it outside"),
			as(g.Render, "render a plain-text file"),
			as(g.Theme, "choose a theme"),
			as(g.Wide, "full width / reading width"),
			as(g.Reload, "reload the config"),
			as(g.Clear, "clear find and selection"),
			as(g.Help, "this screen"),
			as(g.Quit, "quit"),
		}},
		{"Open and search", -1, []key.Binding{
			as(r.QuickOpen, "open a file of this folder"),
			as(r.Open, "open any path"),
			as(r.Search, "search the folder's files"),
			as(r.Forward, "forward again"),
			as(r.Mark, "bookmark this place"),
			as(r.Marks, "list the bookmarks"),
		}},
		{"Sidebar", -1, []key.Binding{
			as(r.Sidebar, "show or hide"),
			as(r.Narrower, "narrower"),
			as(r.Wider, "wider"),
			keys.Display("drag edge", "resize"),
		}},
		{"Lists", ctxChoose, []key.Binding{
			keys.Display("↑/↓", "choose"),
			keys.Display("enter", "open, or change"),
			keys.Display("←/→", "change a setting"),
			keys.Display("tab", "complete a path"),
			keys.Display("ctrl+e", "edit at a search hit"),
			keys.Display("delete", "remove a bookmark"),
			keys.Display("esc", "close"),
		}},
		{"Files", ctxFiles, append(moves("move up", "move down"),
			as(n.Open, "open file / toggle folder"),
			as(n.Collapse, "close folder / go to parent"),
		)},
		{"Contents", ctxOutline, append(moves("move up", "move down"),
			as(n.Open, "jump to the heading"),
			keys.Display("/", "filter headings in this pane"),
		)},
		{"Document", ctxDoc, append(moves("scroll up", "scroll down"),
			as(n.Open, "follow the picked link"),
			as(g.NextMatch, "next match"),
			as(g.PrevMatch, "previous match"),
		)},
		{"Code blocks", ctxDoc, []key.Binding{
			as(g.Copy, "copy the code block on screen"),
			keys.Display("click label", "copy that block"),
		}},
		{"This file", ctxDoc, []key.Binding{
			as(r.Source, "source view and back"),
			as(r.GoTo, "go to a line"),
			as(r.Filter, "show only matching lines"),
			as(r.Zoom, "focus a block, table or record"),
			as(r.Settings, "settings for this file"),
			as(n.Collapse, "wide lines: move left"),
			as(n.Open, "wide lines: move right"),
		}},
		{"Find", ctxFind, []key.Binding{
			keys.Display("type", "search as you type"),
			keys.Display("enter", "keep the matches"),
			keys.Display("esc", "clear and close"),
			keys.Display("c:pattern", "code blocks by language or code (regex); y copies"),
			as(g.NextMatch, "then: next match"),
			as(g.PrevMatch, "then: previous match"),
		}},
		{"Headings", ctxJump, []key.Binding{
			keys.Display("type", "filter the headings"),
			keys.Display("↑/↓", "choose"),
			keys.Display("enter", "jump to the heading"),
			keys.Display("esc", "close"),
		}},
		{"Link list", ctxLinks, []key.Binding{
			as(n.Up, "previous link"),
			as(n.Down, "next link"),
			as(n.Top, "first link"),
			as(n.Bottom, "last link"),
			as(g.Copy, "copy the destination"),
			keys.Display("shift+←/→", "scroll destination details"),
			keys.Display("enter", "follow the link"),
			keys.Display("esc", "close"),
		}},
		{"Lint list", ctxLint, []key.Binding{
			keys.Display("shift+←/→", "scroll finding details"),
			as(n.Up, "previous finding"),
			as(n.Down, "next finding"),
			keys.Display("enter", "show the finding"),
			as(g.Edit, "edit at that line"),
			keys.Display("esc", "close"),
		}},
		{"Theme picker", ctxTheme, []key.Binding{
			keys.Display("/", "filter this group"),
			as(n.Up, "preview the previous"),
			as(n.Down, "preview the next"),
			as(k.Picker.NextGroup, "next group"),
			as(k.Picker.PrevGroup, "previous group"),
			keys.Display("enter", "keep the theme"),
			keys.Display("esc", "back to your theme"),
		}},
		{"Mouse", -1, []key.Binding{
			keys.Display("wheel", "scroll under the pointer"),
			keys.Display("shift+wheel", "move wide lines sideways"),
			keys.Display("click", "focus, open, follow"),
			keys.Display("ctrl+click", "follow a link"),
			keys.Display("drag", "select and copy"),
		}},
	}
}

// helpLines lays out the ? screen at most w cells wide: the section the user came from first, then
// Everywhere, then the rest.
func (m *model) helpLines(w int) []string {
	var here, rest []section
	for _, s := range sections(m.keys) {
		if s.ctx == m.helpFrom {
			here = append(here, s)
		} else {
			rest = append(rest, s)
		}
	}
	blocks := make([][]string, 0, len(here)+len(rest))
	for i, s := range slices.Concat(here, rest) {
		blocks = append(blocks, s.lines(i == 0 && s.ctx >= 0))
	}
	return append(inColumns(blocks, w), m.filesHelp(w)...)
}

// lines are a section's title and its keys, one to a row, with a blank row at the end.
func (s section) lines(here bool) []string {
	title := strings.ToUpper(s.name)
	if here {
		title = styles.Accent.Wrap(title) + styles.Muted.Wrap("  you are here")
	} else {
		title = styles.Section.Wrap(title)
	}
	keyW := 0
	for _, b := range s.keys {
		keyW = max(keyW, ansi.StringWidth(b.Help().Key))
	}
	out := []string{title}
	for _, b := range s.keys {
		h := b.Help()
		out = append(out, pad(styles.Overlay.Shortcut.Wrap(" "+h.Key+" "), keyW+2)+"  "+styles.Text.Wrap(h.Desc))
	}
	return append(out, "")
}

// inColumns packs blocks into as many columns as fit in w cells, each block into the shortest column so far.
func inColumns(blocks [][]string, w int) []string {
	const gap = 4
	colW := 0
	for _, b := range blocks {
		for _, l := range b {
			colW = max(colW, ansi.StringWidth(l))
		}
	}
	cols := make([][]string, max(min((w+gap)/(colW+gap), len(blocks)), 1))
	for _, b := range blocks {
		shortest := 0
		for c := range cols {
			if len(cols[c]) < len(cols[shortest]) {
				shortest = c
			}
		}
		cols[shortest] = append(cols[shortest], b...)
	}
	h := 0
	for _, c := range cols {
		h = max(h, len(c))
	}
	out := make([]string, h-1) // the last row is a block's trailing blank
	for r := range out {
		var b strings.Builder
		for c, col := range cols {
			cell := ""
			if r < len(col) {
				cell = col[r]
			}
			if c < len(cols)-1 {
				cell = pad(cell, colW+gap)
			}
			b.WriteString(cell)
		}
		out[r] = ansi.Truncate(b.String(), w, "…")
	}
	return out
}

// filesHelp ends the ? screen, under a rule: every file mcat reads or writes, so nothing it keeps is
// hidden. The history file is listed while history is on.
// The themes folder is listed whether or not it exists, so you know where your own themes go.
func (m *model) filesHelp(w int) []string {
	var rows [][2]string
	for i, f := range config.Files() {
		if f == "" {
			continue
		}
		label, note := "config", ""
		if i > 0 {
			label = "local"
		}
		if _, err := os.Stat(f); err != nil {
			note = "  (not created)"
		}
		rows = append(rows, [2]string{label, config.TildePath(f) + note})
	}
	if d := config.ThemesDir(config.Files()); d != "" {
		note := "  (not created)"
		if _, err := os.Stat(d); err == nil {
			note = "  (one .yaml per theme)"
		}
		rows = append(rows, [2]string{"themes", config.TildePath(d) + string(filepath.Separator) + note})
	}
	if m.remember && m.historyFile != "" {
		rows = append(rows, [2]string{"history", config.TildePath(m.historyFile)})
	}
	out := []string{"", styles.Faint.Wrap(strings.Repeat("─", w)), styles.Muted.Wrap("FILES")}
	for _, r := range rows {
		out = append(out, ansi.Truncate(styles.Section.Wrap(pad(r[0], 7))+"  "+styles.Text.Wrap(r[1]), w, "…"))
	}
	return out
}

// helpTitle names the ? screen after the section it was opened from.
func (m *model) helpTitle() string {
	for _, s := range sections(m.keys) {
		if s.ctx == m.helpFrom {
			return "Keys · " + s.name
		}
	}
	return "Keys"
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
		ctxAsk:     {keys.Display("enter", "ok"), keys.Display("esc", "cancel")},
		ctxChoose:  {keys.Display("↑/↓", "choose"), keys.Display("enter", "open"), keys.Display("esc", "close")},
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

func (m *model) openHelp() {
	m.helpFrom = m.context()
	m.showHelp = true
	m.helpView.GotoTop()
	m.refreshHelp()
}
