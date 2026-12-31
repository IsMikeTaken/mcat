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

// pointer is a mouse event, taken apart once: what happened, and where.
type pointer struct {
	tea.Mouse
	press, motion, release, wheel bool
}

func pointerOf(msg tea.MouseMsg) pointer {
	p := pointer{Mouse: msg.Mouse()}
	switch msg.(type) {
	case tea.MouseClickMsg:
		p.press = true
	case tea.MouseMotionMsg:
		p.motion = true
	case tea.MouseReleaseMsg:
		p.release = true
	case tea.MouseWheelMsg:
		p.wheel = true
	}
	return p
}

// click reports a press of the left button.
func (p pointer) click() bool { return p.press && p.Button == tea.MouseLeft }

// vertical is the way the wheel turned: -1 up, 1 down, 0 for anything else.
func (p pointer) vertical() int {
	switch {
	case p.wheel && p.Button == tea.MouseWheelUp:
		return -1
	case p.wheel && p.Button == tea.MouseWheelDown:
		return 1
	}
	return 0
}

// sideways is the way the wheel moves wide lines: -1 left, 1 right, 0 for neither. Shift turns an
// ordinary wheel sideways.
func (p pointer) sideways() int {
	switch {
	case p.wheel && p.Button == tea.MouseWheelLeft:
		return -1
	case p.wheel && p.Button == tea.MouseWheelRight:
		return 1
	case p.Mod.Contains(tea.ModShift):
		return p.vertical()
	}
	return 0
}

// mouse handles a mouse event. What is on top gets it first: an overlay, the sidebar's edge, the contents
// filter, and then the pane under the pointer.
func (m *model) mouse(msg tea.MouseMsg) {
	if m.doc == nil {
		return
	}
	e := pointerOf(msg)
	m.ptr, m.ptrIn = doc.Pos{Line: e.Y, Col: e.X}, true // View draws hover from it
	if m.overlayMouse(e) || m.sidebarMouse(e) || m.outlineMouse(e) {
		return
	}
	p, inPane := m.paneAt(e.X, e.Y)
	switch {
	case !inPane && !m.selecting:
	case p == docPane && e.sideways() != 0:
		m.pan(e.sideways())
	case e.vertical() != 0:
		m.wheelPane(p, 3*e.vertical())
	case e.click():
		m.clickPane(p, e)
	case e.motion && m.selecting:
		m.dragSelection(e)
	case e.release && m.selecting:
		m.endSelection()
	}
}

// overlayMouse gives an event to the open overlay, and reports whether there is one.
func (m *model) overlayMouse(e pointer) bool {
	if n, cur := m.overlayRows(); cur != nil {
		m.tableMouse(e, n, cur)
		return true
	}
	switch {
	case m.showHelp && e.wheel:
		if d := e.vertical(); d < 0 {
			m.helpView.ScrollUp(3)
		} else if d > 0 {
			m.helpView.ScrollDown(3)
		}
	case m.picking:
		m.pickerMouse(e)
	case m.showHelp || len(m.orphans) > 0: // keyboard driven; a click closes help
		if e.click() {
			m.showHelp = false
		}
	default:
		return false
	}
	return true
}

// tableMouse moves through a table overlay of n rows with the wheel. A click on a row picks it, like enter.
func (m *model) tableMouse(e pointer, n int, cur *int) {
	if n > 0 && m.panelBounds(n).has(e.X, e.Y) {
		*cur = max(0, min(n-1, *cur+e.vertical()))
	}
	if i := m.overlayRow(n, *cur, e.X, e.Y); e.click() && i >= 0 {
		*cur = i
		m.cmds = append(m.cmds, m.key(tea.KeyPressMsg{Code: tea.KeyEnter}))
	}
}

// pickerMouse handles a click in the theme picker. Its box is drawn in named layers, so the layer under the
// pointer says what was clicked.
func (m *model) pickerMouse(e pointer) {
	f := &m.themeFilter
	if !e.click() || f.layers == nil {
		return
	}
	kind, value, _ := strings.Cut(f.layers.Hit(e.X-f.x, e.Y-f.y).ID(), "/")
	switch kind {
	case "action":
		switch value {
		case "apply":
			m.applyPick()
		case "cancel":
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

// sidebarMouse drags the sidebar's edge and switches its tabs. It reports whether the event was for either.
func (m *model) sidebarMouse(e pointer) bool {
	side := m.side()
	if side.w == 0 || m.w < minSideW {
		return false
	}
	right := m.sidebar == "right"
	edge := side.x + side.w // the column between the sidebar and the document
	if right {
		edge = side.x - 1
	}
	switch {
	case e.click() && e.X == edge:
		m.dragging = true
	case e.motion && m.dragging && right:
		m.resizeSidebar(m.w - e.X)
	case e.motion && m.dragging:
		m.resizeSidebar(e.X + 1)
	case e.release && m.dragging:
		m.dragging = false
	case e.click() && m.sidebar == "tabs" && e.Y == 0 && side.has(e.X, e.Y):
		m.tab = filesPane // the header names both: its right half is the contents
		if e.X >= side.x+side.w/2 {
			m.tab = tocPane
		}
		m.focus = m.tab
	default:
		return false
	}
	return true
}

// outlineMouse handles the pointer while the contents list is filtered. A click elsewhere ends the filter
// and goes on to the pane it was in.
func (m *model) outlineMouse(e pointer) bool {
	o := m.outline
	if o == nil {
		return false
	}
	if p, ok := m.paneAt(e.X, e.Y); !ok || p != tocPane {
		if e.press {
			m.closeOutline(false)
		}
		return !e.press
	}
	_, toc, _ := m.layout()
	if e.wheel {
		if d := e.vertical(); d < 0 {
			o.rows.bl.CursorUp()
		} else if d > 0 {
			o.rows.bl.CursorDown()
		}
		m.previewOutline()
	} else if i := o.rows.at(e.Y - toc.inner().y - 1); e.click() && i >= 0 {
		o.rows.selectItem(i)
		m.closeOutline(true)
	}
	return true
}

// wheelPane scrolls a pane by d rows.
func (m *model) wheelPane(p pane, d int) {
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
}

// clickPane focuses a pane and picks what is under the pointer: a file, a heading, or the start of a
// selection. Ctrl follows a link at once.
func (m *model) clickPane(p pane, e pointer) {
	m.focus, m.msg = p, ""
	files, toc, _ := m.layout()
	files, toc = files.inner(), toc.inner()
	area := m.docArea()
	switch {
	case p == filesPane && files.has(e.X, e.Y) && m.files.at(e.Y-files.y) >= 0:
		m.files.selectItem(m.files.at(e.Y - files.y))
		m.activate(m.files.cur())
	case p == tocPane && toc.has(e.X, e.Y):
		m.previewContentsRow(e.Y - toc.y)
	case p == docPane && area.has(e.X, e.Y):
		at := m.posAt(e.X-area.x, e.Y-area.y)
		if !e.Mod.Contains(tea.ModCtrl) {
			m.selA, m.selB, m.selecting, m.selected = at, at, true, false
		} else if l := m.doc.LinkAt(at); l != nil {
			m.follow(l.Target)
		}
	}
}

// dragSelection extends the selection to the pointer. Dragging past an edge scrolls.
func (m *model) dragSelection(e pointer) {
	area := m.docArea()
	if e.Y < area.y {
		m.scrollTo(m.top() - 1)
	} else if e.Y >= area.y+area.h {
		m.scrollTo(m.top() + 1)
	}
	m.selB = m.posAt(max(min(e.X-area.x, area.w-1), 0), max(min(e.Y-area.y, area.h-1), 0))
	m.selected = m.selB != m.selA
}

// endSelection copies what was selected. A click without a drag copies the code block whose label it hit,
// or follows a link, like a browser.
func (m *model) endSelection() {
	m.selecting = false
	if m.selected {
		text := m.doc.Text(m.selA, m.selB)
		m.cmds = append(m.cmds, copyText(text))
		m.msg = fmt.Sprintf("copied %d characters", utf8.RuneCountInString(text))
	} else if i := slices.IndexFunc(m.doc.Blocks, func(b doc.Block) bool { return b.From == m.selA.Line }); i >= 0 {
		m.copyBlock(m.doc.Blocks[i])
	} else if l := m.doc.LinkAt(m.selA); l != nil {
		m.follow(l.Target)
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
