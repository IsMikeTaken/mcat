package ui

import (
	"context"
	"regexp"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/doc"
)

// codeQuery is a find for code blocks: c: or code:, then a pattern (see doc.findCode).
var codeQuery = regexp.MustCompile(`^(?i)(c|code):(.*)$`)

type findJob struct {
	cancel context.CancelFunc
	run    tea.Cmd
}

type findFinished struct {
	job     *findJob
	matches doc.Matches
	code    bool
}

func (m *model) clearSearch() {
	if m.findJob != nil {
		m.findJob.cancel()
		m.findJob = nil
	}
	m.matches, m.codeFind = doc.Matches{}, false
}

func (m *model) search() {
	m.clearSearch()
	d, q := m.doc, m.find.Value()
	if d == nil || q == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &findJob{cancel: cancel}
	j.run = func() tea.Msg {
		defer cancel()
		if c := codeQuery.FindStringSubmatch(q); c != nil {
			return findFinished{j, d.SearchCode(ctx, c[2]), true}
		}
		return findFinished{j, d.Search(ctx, q), false}
	}
	m.findJob = j
	m.cmds = append(m.cmds, j.run)
}

func (m *model) step(d int) {
	if n := m.matches.Count(); n > 0 {
		m.match = (m.match + d + n) % n
		m.showMatch()
	}
}

// updateFilter forwards typing, paste and cursor messages to the active field.
func (m *model) updateFilter(msg tea.Msg) tea.Cmd {
	input, changed := &m.find, m.search
	if m.outline != nil {
		input, changed = &m.jumpIn, m.filterOutline
	} else if m.jumping {
		input, changed = &m.jumpIn, m.filterJump
	}
	before := input.Value()
	var cmd tea.Cmd
	*input, cmd = input.Update(msg)
	if before != input.Value() {
		changed()
	}
	return cmd
}

func (m *model) openFind() tea.Cmd {
	m.finding = true
	return m.find.Focus()
}

// findKey takes a key in the find box. It takes typed text, so only esc and enter are special.
func (m *model) findKey(k tea.KeyMsg) tea.Cmd {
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

// findDone shows a finished search, on the first match at or below the top line.
func (m *model) findDone(msg findFinished) {
	if msg.job != m.findJob {
		return
	}
	m.findJob = nil
	m.matches, m.codeFind = msg.matches, msg.code
	if n := m.matches.Count(); n != 0 {
		m.match = m.matches.FirstAtOrAfter(m.top()) % n
		m.showMatch()
	}
}
