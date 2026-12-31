package ui

import (
	"context"
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/doc"
)

type lintJob struct {
	cancel context.CancelFunc
	run    tea.Cmd
}

type lintFinished struct {
	job    *lintJob
	issues []doc.Issue
	err    error
}

func (m *model) runLint() {
	if m.lintJob != nil {
		return
	}
	if !doc.IsMarkdown(m.doc.Path) {
		m.msg = "lint: only markdown files can be linted"
		return
	}
	path := m.doc.Path
	ctx, cancel := context.WithCancel(context.Background())
	j := &lintJob{cancel: cancel}
	j.run = func() tea.Msg {
		defer cancel()
		issues, err := doc.LintContext(ctx, path)
		return lintFinished{j, issues, err}
	}
	m.lintJob = j
	m.msg = "lint: checking…"
	m.cmds = append(m.cmds, j.run)
}

func (m *model) showLint(issues []doc.Issue, err error) {
	m.panel = pickerPanel{}
	switch {
	case err != nil:
		m.msg = "lint: " + err.Error()
	case len(issues) == 0:
		m.msg = "lint: no issues ✓"
	default:
		m.msg = ""
		m.issues, m.lintCur, m.linting = issues, 0, true
	}
}

// lintKey drives the lint list: enter shows the issue in the document, e opens the editor on its line.
func (m *model) lintKey(k tea.KeyMsg) tea.Cmd {
	n, g := m.keys.Nav, m.keys.Global
	switch {
	case k.String() == "shift+right":
		m.panel.detailOffset = min(m.panel.detailOffset+1, m.panel.detailMax)
	case k.String() == "shift+left":
		m.panel.detailOffset = max(m.panel.detailOffset-1, 0)
	case key.Matches(k, n.Up):
		m.lintCur = max(m.lintCur-1, 0)
	case key.Matches(k, n.Down):
		m.lintCur = min(m.lintCur+1, len(m.issues)-1)
	case key.Matches(k, g.Edit):
		m.linting = false
		return edit(m.doc.Path, m.issues[m.lintCur].Line)
	case key.Matches(k, n.Open) || k.String() == "enter":
		m.linting = false
		is := m.issues[m.lintCur]
		line := m.doc.RenderedLine(is.Line)
		m.selA, m.selB, m.selected = doc.Pos{Line: line, Col: 0}, doc.Pos{Line: line, Col: m.docArea().w}, true // mark the line; esc clears it
		m.reveal(line)
		m.msg = fmt.Sprintf("line %d: %s", is.Line, is.Text)
	case key.Matches(k, g.Clear, g.Lint, g.Quit) || k.String() == "esc":
		m.linting = false
	}
	return nil
}
