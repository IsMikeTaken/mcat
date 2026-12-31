package ui

import (
	"path/filepath"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/doc"
)

// action is something a key does, whatever has the focus.
type action struct {
	key key.Binding
	run func() tea.Cmd
}

// call is an action's run for a method that starts no command.
func call(f func()) func() tea.Cmd {
	return func() tea.Cmd {
		f()
		return nil
	}
}

// key handles a key press: what is open over the screen gets it first, then the actions that work
// everywhere, then the focused pane.
func (m *model) key(k tea.KeyMsg) tea.Cmd {
	if m.doc == nil { // the first file is still rendering
		if key.Matches(k, m.keys.Global.Quit) {
			return tea.Quit
		}
		return nil
	}
	if cmd, taken := m.overlayKey(k); taken {
		return cmd
	}
	m.msg = ""
	if m.zoomed != nil && (key.Matches(k, m.keys.Read.Zoom, m.keys.Global.Back) || k.String() == "esc") {
		m.unzoom()
		return nil
	}
	for _, a := range m.actions() {
		if key.Matches(k, a.key) {
			return a.run()
		}
	}
	switch m.focus {
	case filesPane:
		m.filesKey(k)
	case tocPane:
		if m.listKey(&m.toc, k) {
			m.scrollTo(m.doc.Headings[m.toc.cur()].Line)
		}
	default:
		m.docKey(k)
	}
	return nil
}

// overlayKey gives a key to what is open over the screen or in the status bar, and reports whether
// anything is.
func (m *model) overlayKey(k tea.KeyMsg) (cmd tea.Cmd, taken bool) {
	quit := key.Matches(k, m.keys.Global.Quit)
	switch {
	case quit && (len(m.orphans) > 0 || m.showHelp):
		return tea.Quit, true
	case len(m.orphans) > 0:
		return m.orphanKey(k), true
	case m.showHelp:
		m.helpKey(k)
	case m.picking:
		m.pickKey(k)
	case m.linting:
		return m.lintKey(k), true
	case m.listing:
		m.linksKey(k)
	case m.outline != nil:
		return m.outlineKey(k), true
	case m.jumping:
		return m.jumpKey(k), true
	case m.asking != nil:
		return m.askKey(k), true
	case m.chooser != nil:
		return m.chooserKey(k), true
	case m.finding:
		return m.findKey(k), true
	default:
		return nil, false
	}
	return nil, true
}

// actions lists what the keys do everywhere, in order: when a key is bound twice, the first one wins.
func (m *model) actions() []action {
	g, r, p := m.keys.Global, m.keys.Read, m.keys.Panes
	list := []action{
		{g.Quit, func() tea.Cmd { return tea.Quit }},
		{g.Help, call(m.openHelp)},
		{g.Theme, call(m.openPicker)},
		{g.Edit, m.editFile},
		{g.Copy, m.copyHere},
		{r.Source, call(func() { m.setView(func(v *doc.View) { v.Source = !v.Source }) })},
		{r.Zoom, call(m.zoom)},
		{r.GoTo, m.goToLine},
		{r.Filter, m.askFilter},
		{r.Forward, call(m.forward)},
		{r.Mark, m.addMark},
		{r.Marks, func() tea.Cmd { return m.editMarks("", nil) }},
		{r.Open, m.openPath},
		{r.QuickOpen, m.quickOpen},
		{r.Search, m.searchFolder},
		{r.Settings, m.fileSettings},
		{g.Wide, call(m.toggleWidth)},
		{g.Lint, call(m.runLint)},
		{g.Render, call(m.renderAnyway)},
	}
	if m.focus == tocPane {
		list = append(list, action{key.NewBinding(key.WithKeys("/")), m.openOutline})
	}
	list = append(list,
		action{g.Find, m.openFind},
		action{g.Reload, func() tea.Cmd { return reloadConfig }},
		action{p.Files, call(func() { m.focusPane(filesPane) })},
		action{p.Contents, call(func() { m.focusPane(tocPane) })},
		action{p.Document, call(func() { m.focusPane(docPane) })},
		action{r.Sidebar, call(m.toggleSidebar)},
		action{r.Narrower, call(func() { m.widenSidebar(-4) })},
		action{r.Wider, call(func() { m.widenSidebar(4) })},
	)
	if m.drawer {
		list = append(list, m.drawerActions()...)
	}
	return append(list,
		action{m.keys.Links.Next, call(func() { m.stepLink(1) })},
		action{m.keys.Links.Prev, call(func() { m.stepLink(-1) })},
		action{m.keys.Links.List, call(m.openLinks)},
		action{m.keys.Heads.Jump, m.openJump},
		action{m.keys.Heads.Next, call(func() { m.stepHeading(1) })},
		action{m.keys.Heads.Prev, call(func() { m.stepHeading(-1) })},
		action{p.Next, call(func() { m.cycle(1) })},
		action{p.Prev, call(func() { m.cycle(-1) })},
		action{g.Back, call(m.back)},
		action{g.NextMatch, call(func() { m.step(1) })},
		action{g.PrevMatch, call(func() { m.step(-1) })},
		action{g.Clear, call(m.clear)},
	)
}

// drawerActions are the keys that close the sidebar when it is open over the document: esc, and opening
// something from it.
func (m *model) drawerActions() []action {
	shut := func() { m.relayout(func() { m.drawer = false }) }
	list := []action{{key.NewBinding(key.WithKeys("esc")), call(shut)}}
	if m.focus == tocPane || m.focus == filesPane && !m.rows[m.files.cur()].dir {
		list = append(list, action{m.keys.Nav.Open, call(func() {
			if m.focus == filesPane {
				m.activate(m.files.cur())
			} else if i := m.toc.cur(); i < len(m.doc.Headings) {
				m.scrollTo(m.doc.Headings[i].Line)
			}
			shut()
		})})
	}
	return list
}

// clear drops the find, the selection and the picked link. With none of those, it drops the line filter.
func (m *model) clear() {
	if m.matches.Count() == 0 && !m.selected && m.link < 0 && m.viewOf(m.doc.Path).Filter != "" {
		m.setView(func(v *doc.View) { v.Filter = "" })
	}
	m.clearSearch()
	m.selected, m.link = false, -1
	m.find.SetValue("")
}

// editFile opens the file in the editor, or in its own app when it isn't text.
func (m *model) editFile() tea.Cmd {
	if !doc.IsText(m.doc.Format) {
		m.msg = "opening " + filepath.Base(m.doc.Path)
		return openFile(m.doc.Path)
	}
	return edit(m.doc.Path, 0)
}

// filesKey moves through the file list. Moving onto a file opens it; a folder opens on request.
func (m *model) filesKey(k tea.KeyMsg) {
	n := m.keys.Nav
	if key.Matches(k, n.Collapse) {
		m.collapse()
		return
	}
	before := m.files.cur()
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
	if i := m.files.cur(); key.Matches(k, n.Open) || before != i && !m.rows[i].dir {
		m.activate(i)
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
		} else {
			m.pan(1)
		}
	case key.Matches(k, n.Collapse):
		m.pan(-1)
	}
}
