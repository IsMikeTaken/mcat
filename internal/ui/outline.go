package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	blist "charm.land/bubbles/v2/list"

	"github.com/IsMikeTaken/mcat/internal/history"
)

// outlineSearch keeps a temporary results list while the original contents cursor stays in place.
type outlineSearch struct {
	rows   list
	hits   []int
	titles []string
	origin history.Place
}

func (m *model) openOutline() tea.Cmd {
	o := &outlineSearch{rows: newList("No matching headings"), origin: history.PlaceOf(m.doc, m.top())}

	m.outline = o
	m.jumpIn.SetValue("")
	m.filterOutline()
	return m.jumpIn.Focus()
}

func (m *model) filterOutline() {
	o := m.outline
	if o.titles == nil {
		for _, h := range m.doc.Headings {
			o.titles = append(o.titles, h.Title)
		}
	}
	o.hits = nil
	query := strings.TrimSpace(m.jumpIn.Value())
	labels := make([]string, 0, len(m.doc.Headings))
	add := func(i int) {
		o.hits = append(o.hits, i)
		labels = append(labels, string(m.toc.bl.Items()[i].(listItem)))
	}
	if query == "" {
		for i := range m.doc.Headings {
			add(i)
		}
	} else {
		for _, match := range blist.DefaultFilter(query, o.titles) {
			add(match.Index)
		}
	}
	o.rows.setItems(labels)
	o.rows.selectItem(0)
	if query == "" || len(labels) == 0 {
		if query == "" {
			o.rows.selectItem(m.toc.cur())
		}
		m.scrollTo(o.origin.Line(m.doc))
	} else {
		m.previewOutline()
	}
}

func (m *model) previewOutline() {
	o := m.outline
	if i := o.rows.cur(); i >= 0 && i < len(o.hits) {
		m.scrollTo(m.doc.Headings[o.hits[i]].Line)
	}
}

func (m *model) closeOutline(commit bool) {
	o := m.outline
	if o == nil {
		return
	}
	if i := o.rows.cur(); commit && i >= 0 && i < len(o.hits) {
		m.toc.selectItem(o.hits[i])
		m.previewOutline()
	} else {
		m.scrollTo(o.origin.Line(m.doc))
	}
	m.outline = nil
	m.jumpIn.Blur()
}

func (m *model) outlineKey(k tea.KeyMsg) tea.Cmd {
	rows := &m.outline.rows
	switch k.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc":
		m.closeOutline(false)
	case "enter":
		m.closeOutline(true)
	case "up":
		rows.bl.CursorUp()
		m.previewOutline()
	case "down":
		rows.bl.CursorDown()
		m.previewOutline()
	case "pgup":
		rows.bl.PrevPage()
		m.previewOutline()
	case "pgdown":
		rows.bl.NextPage()
		m.previewOutline()
	default:
		return m.updateFilter(k)
	}
	return nil
}

// openJump lists the document's headings to filter and jump to, starting on the one being read.
func (m *model) openJump() tea.Cmd {
	if len(m.doc.Headings) == 0 {
		m.msg = "no headings in this file"
		return nil
	}
	m.markHeading() // cheap, and right even if top moved outside Update
	m.jumping = true
	m.jumpIn.SetWidth(max(1, m.w-12))
	m.jumpIn.SetValue("")
	m.filterJump()
	m.jumpCur = max(m.toc.mark, 0)
	return m.jumpIn.Focus()
}

// filterJump keeps the headings whose title holds the typed text, ignoring case: titles that start with it
// first, then the rest, each in document order. Substrings only, so a hit is always readable in the title.
func (m *model) filterJump() {
	m.panel = pickerPanel{}
	q := strings.ToLower(strings.TrimSpace(m.jumpIn.Value()))
	var prefix, inside []int
	for i, h := range m.doc.Headings {
		switch t := strings.ToLower(h.Title); {
		case strings.HasPrefix(t, q):
			prefix = append(prefix, i)
		case strings.Contains(t, q):
			inside = append(inside, i)
		}
	}
	m.jumpHits, m.jumpCur = slices.Concat(prefix, inside), 0
}

// jumpKey drives the heading list. Letters go to the filter, so only the arrows move the cursor.
func (m *model) jumpKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		m.jumping = false
	case "enter":
		m.jumping = false
		if len(m.jumpHits) > 0 {
			m.scrollTo(m.doc.Headings[m.jumpHits[m.jumpCur]].Line)
		}
	case "up":
		m.jumpCur = max(m.jumpCur-1, 0)
	case "down":
		m.jumpCur = max(min(m.jumpCur+1, len(m.jumpHits)-1), 0)
	default:
		return m.updateFilter(k)
	}
	return nil
}
