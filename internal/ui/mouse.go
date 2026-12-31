package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/doc"
)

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
	if side := m.side(); side.w > 0 && m.w >= minSideW {
		edge := side.x + side.w // the column between the sidebar and the document
		if m.sidebar == "right" {
			edge = side.x - 1
		}
		switch {
		case press && e.Button == tea.MouseLeft && e.X == edge:
			m.dragging = true
			return
		case motion && m.dragging:
			if w := e.X + 1; m.sidebar != "right" {
				m.resizeSidebar(w)
			} else {
				m.resizeSidebar(m.w - e.X)
			}
			return
		case release && m.dragging:
			m.dragging = false
			return
		case press && e.Button == tea.MouseLeft && m.sidebar == "tabs" && e.Y == 0 && side.has(e.X, e.Y):
			m.tab = filesPane // the header names both: its right half is the contents
			if e.X >= side.x+side.w/2 {
				m.tab = tocPane
			}
			m.focus = m.tab
			return
		}
	}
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

	case wheel && p == docPane && (e.Button == tea.MouseWheelLeft || e.Button == tea.MouseWheelRight ||
		e.Mod.Contains(tea.ModShift) && (e.Button == tea.MouseWheelUp || e.Button == tea.MouseWheelDown)):
		if e.Button == tea.MouseWheelLeft || e.Button == tea.MouseWheelUp {
			m.pan(-1)
		} else {
			m.pan(1)
		}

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
			at := m.posAt(e.X-di.x, e.Y-di.y)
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
		m.selB = m.posAt(max(min(e.X-di.x, di.w-1), 0), y)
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

// pointerAt is the document position under the mouse pointer, and whether it is over the document.
func (m *model) pointerAt() (doc.Pos, bool) {
	da := m.docArea()
	if !m.ptrIn || !da.has(m.ptr.Col, m.ptr.Line) {
		return doc.Pos{Line: -1, Col: -1}, false
	}
	return m.posAt(m.ptr.Col-da.x, m.ptr.Line-da.y), true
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
	case m.chooser != nil:
		return len(m.chooser.rows), &m.chooser.cur
	}
	return 0, nil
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
