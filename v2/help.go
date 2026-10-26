package main

import (
	"os"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"
)

// section is one place in mark and the keys that work there, as the ? screen lists them.
type section struct {
	name string
	ctx  uiContext // the context it belongs to; -1 for sections that aren't one (everywhere, mouse)
	keys []key.Binding
}

// as is b described for one section, still showing all of b's keys.
func as(b key.Binding, desc string) key.Binding {
	return key.NewBinding(key.WithKeys(b.Keys()...), key.WithHelp(b.Help().Key, desc))
}

// Sections lists every key by where it works, with descriptions for that place. Built from the
// user's bindings, so rebound keys show as they are. Each direction gets its own row, so a section
// stays narrow enough to sit beside others.
func (k KeyMap) Sections() []section {
	n, g, l, p := k.Nav, k.Global, k.Links, k.Panes
	moves := func(up, down string) []key.Binding {
		return []key.Binding{as(n.Up, up), as(n.Down, down), as(n.PageUp, "page up"), as(n.PageDown, "page down"),
			as(n.Top, "to the top"), as(n.Bottom, "to the bottom")}
	}
	return []section{
		{"Everywhere", -1, []key.Binding{
			as(p.Next, "next pane"),
			as(p.Prev, "previous pane"),
			display(p.Files.Help().Key+" "+p.Contents.Help().Key+" "+p.Document.Help().Key, "files, contents, document"),
			as(g.Find, "find in the file"),
			as(l.Next, "pick the next link"),
			as(l.Prev, "pick the previous link"),
			as(l.List, "list every link"),
			as(k.Heads.Jump, "jump to a heading"),
			as(k.Heads.Next, "next heading"),
			as(k.Heads.Prev, "previous heading"),
			as(g.Back, "back to the last file"),
			as(g.Lint, "lint the file"),
			as(g.Edit, "edit the file"),
			as(g.Render, "render a plain-text file"),
			as(g.Theme, "choose a theme"),
			as(g.Wide, "full width / reading width"),
			as(g.Reload, "reload the config"),
			as(g.Clear, "clear find and selection"),
			as(g.Help, "this screen"),
			as(g.Quit, "quit"),
		}},
		{"Files", ctxFiles, append(moves("move up", "move down"),
			as(n.Open, "open file / toggle folder"),
			as(n.Collapse, "close folder / go to parent"),
		)},
		{"Contents", ctxOutline, append(moves("move up", "move down"),
			as(n.Open, "jump to the heading"),
		)},
		{"Document", ctxDoc, append(moves("scroll up", "scroll down"),
			as(n.Open, "follow the picked link"),
			as(g.NextMatch, "next match"),
			as(g.PrevMatch, "previous match"),
		)},
		{"Code blocks", ctxDoc, []key.Binding{
			as(g.Copy, "copy the code block on screen"),
			display("click label", "copy that block"),
		}},
		{"Find", ctxFind, []key.Binding{
			display("type", "search as you type"),
			display("enter", "keep the matches"),
			display("esc", "clear and close"),
			display("c:pattern", "code blocks by language or code (regex); y copies"),
			as(g.NextMatch, "then: next match"),
			as(g.PrevMatch, "then: previous match"),
		}},
		{"Headings", ctxJump, []key.Binding{
			display("type", "filter the headings"),
			display("↑/↓", "choose"),
			display("enter", "jump to the heading"),
			display("esc", "close"),
		}},
		{"Link list", ctxLinks, []key.Binding{
			as(n.Up, "previous link"),
			as(n.Down, "next link"),
			as(n.Top, "first link"),
			as(n.Bottom, "last link"),
			display("enter", "follow the link"),
			display("esc", "close"),
		}},
		{"Lint list", ctxLint, []key.Binding{
			as(n.Up, "previous finding"),
			as(n.Down, "next finding"),
			display("enter", "show the finding"),
			as(g.Edit, "edit at that line"),
			display("esc", "close"),
		}},
		{"Theme picker", ctxTheme, []key.Binding{
			as(n.Up, "preview the previous"),
			as(n.Down, "preview the next"),
			as(k.Picker.NextGroup, "next group"),
			as(k.Picker.PrevGroup, "previous group"),
			display("enter", "keep the theme"),
			display("esc", "back to your theme"),
		}},
		{"Mouse", -1, []key.Binding{
			display("wheel", "scroll under the pointer"),
			display("click", "focus, open, follow"),
			display("ctrl+click", "follow a link"),
			display("drag", "select and copy"),
		}},
	}
}

// helpLines lays out the ? screen at most w cells wide: the section the user came from first, then
// Everywhere, then the rest. Sections are packed into as many columns as fit, each into the shortest
// column so far.
func (m *model) helpLines(w int) []string {
	all := m.keys.Sections()
	var order []section
	for _, s := range all { // where the user is first
		if s.ctx == m.helpFrom {
			order = append(order, s)
		}
	}
	for _, s := range all {
		if s.ctx != m.helpFrom {
			order = append(order, s)
		}
	}

	blocks, colW := make([][]string, len(order)), 0
	for i, s := range order {
		keyW := 0
		for _, b := range s.keys {
			keyW = max(keyW, ansi.StringWidth(b.Help().Key))
		}
		title := strings.ToUpper(s.name)
		if i == 0 && s.ctx >= 0 {
			title = styles.Accent.Wrap(title) + styles.Muted.Wrap("  you are here")
		} else {
			title = styles.Muted.Wrap(title)
		}
		block := []string{title}
		for _, b := range s.keys {
			h := b.Help()
			block = append(block, styles.Accent.Wrap(pad(h.Key, keyW))+"  "+styles.Muted.Wrap(h.Desc))
		}
		for _, l := range block {
			colW = max(colW, ansi.StringWidth(l))
		}
		blocks[i] = append(block, "")
	}

	const gap = 4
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
	return append(out, m.filesHelp(w)...)
}

// filesHelp ends the ? screen, under a rule: every file mark reads or writes, so nothing it keeps is
// hidden. The history file is listed while history is on.
// The themes folder is listed whether or not it exists, so you know where your own themes go.
func (m *model) filesHelp(w int) []string {
	var rows [][2]string
	for i, f := range configFiles() {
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
		rows = append(rows, [2]string{label, tildePath(f) + note})
	}
	if d := themesDir(configFiles()); d != "" {
		note := "  (not created)"
		if _, err := os.Stat(d); err == nil {
			note = "  (one .yaml per theme)"
		}
		rows = append(rows, [2]string{"themes", tildePath(d) + string(filepath.Separator) + note})
	}
	if m.remember && m.historyFile != "" {
		rows = append(rows, [2]string{"history", tildePath(m.historyFile)})
	}
	out := []string{"", styles.Faint.Wrap(strings.Repeat("─", w)), styles.Muted.Wrap("FILES")}
	for _, r := range rows {
		out = append(out, ansi.Truncate(styles.Accent.Wrap(pad(r[0], 7))+"  "+styles.Muted.Wrap(r[1]), w, "…"))
	}
	return out
}

// helpTitle names the ? screen after the section it was opened from.
func (m *model) helpTitle() string {
	for _, s := range m.keys.Sections() {
		if s.ctx == m.helpFrom {
			return "Keys · " + s.name
		}
	}
	return "Keys"
}
