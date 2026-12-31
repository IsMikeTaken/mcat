package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/doc"
)

// flashDelay is how long a copied code block stays framed.
const flashDelay = 1500 * time.Millisecond

// flashMsg ends the frame around a copied code block; an older gen is dropped.
type flashMsg struct{ gen int }

// copyText puts text on the clipboard via OSC 52, which the terminal handles; tests swap it out.
var copyText = tea.SetClipboard

// copyOnScreen copies the first code block at least partly on screen.
// After a code find (c:…) it copies the current match instead.
func (m *model) copyOnScreen() {
	if m.codeFind && m.matches.Count() > 0 {
		at := m.matches.Line(m.match)
		if i := slices.IndexFunc(m.doc.Blocks, func(b doc.Block) bool { return b.From == at }); i >= 0 {
			m.copyBlock(m.doc.Blocks[i])
			return
		}
	}
	for _, b := range m.doc.Blocks {
		if b.To > m.top() && b.From < m.top()+m.viewH() {
			m.copyBlock(b)
			return
		}
	}
	m.msg = "no code block on screen"
}

// copyBlock puts a code block's source on the clipboard and frames the block for a moment, with a popup or,
// when that is turned off, a status message saying so.
func (m *model) copyBlock(b doc.Block) {
	m.cmds = append(m.cmds, copyText(b.Code))
	n, unit := strings.Count(strings.TrimSuffix(b.Code, "\n"), "\n")+1, "lines"
	if n == 1 {
		unit = "line"
	}
	m.flash, m.flashNote = &b, fmt.Sprintf("%s block · %d %s", b.Lang, n, unit)
	if !m.copyPopup {
		m.msg = fmt.Sprintf("copied %s block, %d %s", b.Lang, n, unit)
	}
	m.flashGen++
	gen := m.flashGen
	m.cmds = append(m.cmds, tick(flashDelay, func(time.Time) tea.Msg { return flashMsg{gen} }))
}

// copyHere copies the picked key's path from the contents of a data file, or else the code block on screen.
func (m *model) copyHere() tea.Cmd {
	if i := m.toc.cur(); m.focus == tocPane && i < len(m.doc.Headings) && dataFormat[m.doc.Format] {
		path := keyPath(m.doc.Headings, i)
		m.msg = "copied " + path
		return copyText(path)
	}
	m.copyOnScreen()
	return nil
}
