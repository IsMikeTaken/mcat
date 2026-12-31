package ui

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/IsMikeTaken/mcat/internal/doc"
	"github.com/IsMikeTaken/mcat/internal/history"
)

// rememberPlace saves the file on screen and the place in it under the opened path, when history is on.
// Run calls it with the final model, after the program has ended.
func (m *model) rememberPlace() error {
	if !m.remember || m.historyFile == "" || m.opened == "" || m.doc == nil {
		return nil
	}
	if m.zoomed != nil {
		m.unzoom()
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
		m.ahead, m.fromSearch = nil, false
	}
	top, heading, old := m.top(), m.toc.cur(), m.doc
	m.shown = k
	m.clearSearch()
	m.dropLint()
	m.ruleW = m.ruleWidth(d.Path)
	m.zoomed = nil // a new render replaces the focused block: back to the whole file
	m.doc, m.link, m.selected, m.flash = d, -1, false, nil
	m.scrollTo(0)
	m.toc = newList("no headings")
	m.toc.setItems(headingLabels(d.Headings))
	if h.keep {
		m.keepPlace(old, top, heading)
	} else {
		m.xoff = 0
	}
	m.refreshOutline(old)
	m.showInTree(h)
	if now, err := m.keyFor(d.Path); err == nil && now != k {
		m.stale = true
	}
	if h.then != nil {
		h.then()
	}
}

// dropLint forgets the lint results of the file on screen, and stops a run that hasn't finished.
func (m *model) dropLint() {
	if m.lintJob != nil {
		m.lintJob.cancel()
	}
	m.lintJob, m.lintReady, m.linting, m.issues = nil, nil, false, nil
}

// headingLabels are the rows of the contents list, indented by level.
func headingLabels(headings []doc.Heading) []string {
	labels := make([]string, len(headings))
	for i, h := range headings {
		switch h.Level {
		case 1:
			labels[i] = styles.Section.Wrap(h.Title)
		case 2:
			labels[i] = "  " + styles.Text.Wrap(h.Title)
		default:
			labels[i] = strings.Repeat("  ", max(0, h.Level-2)) + styles.Faint.Wrap("╴ ") + styles.Muted.Wrap(h.Title)
		}
	}
	return labels
}

// keepPlace returns to where the reader was in old, the same file before it was rendered again: as far below
// the same heading, so an edit above or a new width doesn't move them.
func (m *model) keepPlace(old *doc.Doc, top, heading int) {
	m.toc.selectItem(heading) // headings may have changed in an edit, so only the position is kept
	if old != nil {
		top = history.PlaceOf(old, top).Line(m.doc)
	}
	m.scrollTo(top)
	m.search()
	m.xoff = max(min(m.xoff, m.doc.Wide-m.docArea().w), 0)
}

// refreshOutline applies the contents filter to the file shown now, or ends it when that is another file.
func (m *model) refreshOutline(old *doc.Doc) {
	o := m.outline
	if o == nil {
		return
	}
	if old == nil || old.Path != m.doc.Path {
		m.outline = nil
		m.jumpIn.Blur()
		return
	}
	selected := o.rows.cur()
	o.titles = nil
	m.filterOutline()
	o.rows.selectItem(selected)
	if m.jumpIn.Value() != "" {
		m.previewOutline()
	}
}

// showInTree marks the open file in the file list. Opening a file from elsewhere unfolds its folder too.
func (m *model) showInTree(h how) {
	if m.tree == nil {
		return
	}
	reveal := !h.fromTree && !h.keep
	expanded := false
	m.docRel = ""
	if rel, err := filepath.Rel(m.root, m.doc.Path); err == nil {
		m.docRel = filepath.ToSlash(rel)
		expanded = reveal && m.tree.openTo(m.docRel)
	}
	if expanded {
		m.refreshTree()
	} else {
		m.markOpenFile()
	}
	if m.files.mark >= 0 && reveal {
		m.files.selectItem(m.files.mark)
	}
}

// reload renders the open file again for the current theme and width, keeping the reader's place.
func (m *model) reload() { m.open(m.doc.Path, how{keep: true}) }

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
	if line < m.top()+m.doc.Head || line >= m.top()+m.viewH() {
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
	if m.fromSearch && m.lastSearch != nil {
		m.fromSearch = false
		m.cmds = append(m.cmds, m.choose(m.lastSearch))
		return
	}
	if len(m.history) == 0 {
		m.msg = "no previous file"
		return
	}
	last := m.history[len(m.history)-1]
	m.history = m.history[:len(m.history)-1]
	m.ahead = append(m.ahead, m.here())
	m.goTo(last)
}

// forward undoes a back.
func (m *model) forward() {
	if len(m.ahead) == 0 {
		m.msg = "nowhere to go forward to"
		return
	}
	next := m.ahead[len(m.ahead)-1]
	m.ahead = m.ahead[:len(m.ahead)-1]
	m.history = append(m.history, m.here())
	m.goTo(next)
}

func (m *model) goTo(p history.Place) {
	if p.File == m.doc.Path {
		m.scrollTo(p.Line(m.doc))
		return
	}
	m.open(p.File, how{then: func() { m.scrollTo(p.Line(m.doc)) }})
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

func (m *model) title() string {
	if rel, err := filepath.Rel(m.root, m.doc.Path); m.root != "" && err == nil {
		return rel
	}
	return filepath.Base(m.doc.Path)
}
