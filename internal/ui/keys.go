package ui

import (
	"path/filepath"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/doc"
)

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
	case m.asking != nil:
		return m.askKey(k)
	case m.chooser != nil:
		return m.chooserKey(k)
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
	if m.zoomed != nil && (key.Matches(k, m.keys.Read.Zoom, g.Back) || k.String() == "esc") {
		m.unzoom()
		return nil
	}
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
		if !doc.IsText(m.doc.Format) { // not something to edit as text
			m.msg = "opening " + filepath.Base(m.doc.Path)
			return openFile(m.doc.Path)
		}
		return edit(m.doc.Path, 0)
	case key.Matches(k, g.Copy):
		if i := m.toc.cur(); m.focus == tocPane && i < len(m.doc.Headings) && dataFormat[m.doc.Format] {
			path := keyPath(m.doc.Headings, i)
			m.msg = "copied " + path
			return copyText(path)
		}
		m.copyOnScreen()
	case key.Matches(k, m.keys.Read.Source):
		m.setView(func(v *doc.View) { v.Source = !v.Source })
	case key.Matches(k, m.keys.Read.Zoom):
		m.zoom()
	case key.Matches(k, m.keys.Read.GoTo):
		return m.goToLine()
	case key.Matches(k, m.keys.Read.Filter):
		return m.askFilter()
	case key.Matches(k, m.keys.Read.Forward):
		m.forward()
	case key.Matches(k, m.keys.Read.Mark):
		return m.addMark()
	case key.Matches(k, m.keys.Read.Marks):
		return m.editMarks("", nil)
	case key.Matches(k, m.keys.Read.Open):
		return m.openPath()
	case key.Matches(k, m.keys.Read.QuickOpen):
		return m.quickOpen()
	case key.Matches(k, m.keys.Read.Search):
		return m.searchFolder()
	case key.Matches(k, m.keys.Read.Settings):
		return m.fileSettings()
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
		m.relayout(func() {
			if p != docPane { // asking for a pane opens the sidebar
				m.tab, m.hideSide, m.drawer = p, false, m.w < minSideW
			} else {
				m.drawer = false
			}
		})
		if f, t, _ := m.layout(); (p == filesPane && f.w == 0) || (p == tocPane && t.w == 0) {
			m.msg = "no sidebar for a single file"
		} else {
			m.focus = p
		}
	case key.Matches(k, m.keys.Read.Sidebar):
		m.toggleSidebar()
	case key.Matches(k, m.keys.Read.Narrower, m.keys.Read.Wider):
		if s := m.side(); s.w > 0 {
			step := 4
			if key.Matches(k, m.keys.Read.Narrower) {
				step = -4
			}
			m.resizeSidebar(s.w + 1 + step)
		}
	case m.drawer && k.String() == "esc":
		m.relayout(func() { m.drawer = false })
	case m.drawer && m.focus != docPane && key.Matches(k, m.keys.Nav.Open) && (m.focus == tocPane || !m.rows[m.files.cur()].dir):
		// opening something from the drawer closes it
		if m.focus == filesPane {
			m.activate(m.files.cur())
		} else if i := m.toc.cur(); i < len(m.doc.Headings) {
			m.scrollTo(m.doc.Headings[i].Line)
		}
		m.relayout(func() { m.drawer = false })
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
		if m.matches.Count() == 0 && !m.selected && m.link < 0 && m.viewOf(m.doc.Path).Filter != "" {
			m.setView(func(v *doc.View) { v.Filter = "" })
		}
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
		} else {
			m.pan(1)
		}
	case key.Matches(k, n.Collapse):
		m.pan(-1)
	}
}
