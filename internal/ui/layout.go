package ui

import "fmt"

const minSideW = 72 // narrower terminals hide the sidebar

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

// rect is a pane's area: a header row, then content inset by pad columns on each side (inner).
type rect struct{ x, y, w, h, pad int }

func (r rect) has(x, y int) bool { return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h }
func (r rect) inner() rect {
	return rect{r.x + r.pad, r.y + 1, max(r.w-2*r.pad, 0), max(r.h-2, 0), 0}
}

// layout: in split view, files above contents on one side (or one of them at a time) and the document on
// the other; otherwise the document alone. On a narrow terminal the sidebar is a drawer over the document.
// Below are the status line and the key hints. Hidden panes get an empty rect.
func (m *model) layout() (files, toc, doc rect) {
	bodyH := max(m.h-m.footH(), 3)
	alone, narrow := rect{0, 0, m.w, bodyH, m.docPad()}, m.w < minSideW
	if !m.multi() || narrow && !m.drawer || !narrow && m.hideSide {
		return rect{}, rect{}, alone
	}
	sw := m.sideW // wider terminals give the sidebar more room, never the document less than minDocW
	switch {
	case m.w >= 160:
		sw = max(sw, 32)
	case m.w >= 120:
		sw = max(sw, 28)
	}
	sw = min(max(sw, m.treeW+5), m.w/2, m.w-minDocW) // label + cursor gutter + padding + the rule
	if m.sideSet > 0 {
		sw = max(min(m.sideSet, m.w/2, m.w-minDocW), minTreeW)
	}
	x, doc := 0, rect{sw, 0, m.w - sw, bodyH, m.docPad()}
	if narrow {
		sw, doc = max(min(m.w*2/3, 40), minTreeW), alone
	}
	if m.sidebar == "right" {
		x = m.w - sw + 1
		if !narrow {
			doc.x = 0
		}
	}
	if m.sidebar == "tabs" {
		if r := (rect{x, 0, sw - 1, bodyH, sidePad}); m.tab == tocPane {
			return rect{}, r, doc
		} else {
			return r, rect{}, doc
		}
	}
	// Keep the outline directly below the visible tree, with space to navigate both.
	fh := min(max(m.files.count()+2, 4), max(4, bodyH*3/5), max(4, bodyH-4))
	return rect{x, 0, sw - 1, fh, sidePad}, rect{x, fh, sw - 1, bodyH - fh, sidePad}, doc
}

// side is the sidebar's rect, empty when it is closed.
func (m *model) side() rect {
	f, t, _ := m.layout()
	if f.w == 0 {
		return t
	}
	f.h += t.h
	return f
}

// relayout applies a change to the panes, rendering again when the document's width changes.
func (m *model) relayout(change func()) {
	width := m.docArea().w
	change()
	if m.docArea().w != width {
		m.stale = true
	}
	if f, t, _ := m.layout(); m.focus == filesPane && f.w == 0 && t.w == 0 || m.focus == tocPane && f.w == 0 && t.w == 0 {
		m.closeOutline(false)
		m.focus = docPane
	}
}

// toggleSidebar closes or opens the sidebar.
func (m *model) toggleSidebar() {
	if !m.multi() {
		m.msg = "no sidebar for a single file"
		return
	}
	m.relayout(func() {
		if m.w < minSideW {
			if m.drawer = !m.drawer; m.drawer {
				m.focus = m.tab
			}
		} else {
			m.hideSide = !m.hideSide
		}
	})
}

// resizeSidebar sets the sidebar's width, within what layout allows.
func (m *model) resizeSidebar(w int) {
	m.relayout(func() { m.sideSet = max(w, minTreeW) })
}

// docArea is where the document's lines go: inside its pane, at most maxW wide, centred.
func (m *model) docArea() rect { return m.areaFor(m.ruleW) }

// areaFor is docArea for a file whose own max_width is ruleW, -1 for none.
func (m *model) areaFor(ruleW int) rect {
	_, _, d := m.layout()
	a := d.inner()
	if m.h >= 24 {
		a.y++
		a.h -= 2
	}
	limit := m.maxW
	if ruleW >= 0 {
		limit = ruleW
	}
	if limit > 0 && !m.wide && a.w > limit {
		a.x, a.w = a.x+(a.w-limit)/2, limit
	}
	return a
}

// ruleWidth is the max_width path has of its own, from this session or the config, -1 for none.
func (m *model) ruleWidth(path string) int {
	if w, ok := m.widths[path]; ok {
		return w
	}
	w := -1
	for _, r := range m.rules {
		if r.MaxWidth != nil && r.Matches(path) {
			w = *r.MaxWidth
		}
	}
	return w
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

// cycle moves focus through the visible panes.
func (m *model) cycle(d int) {
	f, t, _ := m.layout()
	var panes []pane
	for p, r := range []rect{f, t} {
		if r.w > 0 || m.sidebar == "tabs" && f.w+t.w > 0 {
			panes = append(panes, pane(p))
		}
	}
	panes = append(panes, docPane)
	for i, p := range panes {
		if p == m.focus {
			m.focus = panes[(i+d+len(panes))%len(panes)]
			if m.focus != docPane {
				m.tab = m.focus
			}
			return
		}
	}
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

// focusPane moves the focus to p. Asking for a sidebar pane opens the sidebar.
func (m *model) focusPane(p pane) {
	m.relayout(func() {
		m.drawer = p != docPane && m.w < minSideW
		if p != docPane {
			m.tab, m.hideSide = p, false
		}
	})
	if f, t, _ := m.layout(); p == filesPane && f.w == 0 || p == tocPane && t.w == 0 {
		m.msg = "no sidebar for a single file"
		return
	}
	m.focus = p
}

// widenSidebar makes the sidebar d cells wider, or narrower when d is negative.
func (m *model) widenSidebar(d int) {
	if s := m.side(); s.w > 0 {
		m.resizeSidebar(s.w + 1 + d)
	}
}
