package ui

import (
	"sort"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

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
