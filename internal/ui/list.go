package ui

import (
	"io"
	"strings"

	blist "charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/paginator"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/theme"
)

// list is a pane's list (files, contents): a bubbles list, moving a page at a time, whose rows rowDelegate
// draws in mcat's styles. Callers go through the methods, so the bubbles model's page-relative cursor stays
// its own business.
type list struct {
	bl    blist.Model
	mark  int    // item shown in the accent ("you are here"), -1 for none
	empty string // shown when there are no items
}

func newList(empty string) list {
	bl := blist.New(nil, rowDelegate{mark: -1, hover: -1}, 0, 0)
	bl.SetShowTitle(false)
	bl.SetShowStatusBar(false)
	bl.SetShowHelp(false)
	bl.SetFilteringEnabled(false) // / is find, # the heading jump
	bl.DisableQuitKeybindings()
	return list{bl: bl, mark: -1, empty: empty}
}

func (l *list) count() int { return len(l.bl.Items()) }
func (l *list) cur() int   { return l.bl.Index() }

// top is the first item on the page in view.
func (l *list) top() int { return l.bl.Paginator.Page * l.bl.Paginator.PerPage }

// setItems replaces the items and keeps the cursor on the same index, or the last item.
func (l *list) setItems(items []string) {
	rows := make([]blist.Item, len(items))
	for i, it := range items {
		rows[i] = listItem(it)
	}
	cur := l.cur()
	l.bl.SetItems(rows)
	l.bl.Select(max(min(cur, len(rows)-1), 0))
}

func (l *list) selectItem(i int) { l.bl.Select(max(min(i, l.count()-1), 0)) }

// at is the item on row y of the page in view, or -1 below the last one.
func (l *list) at(y int) int {
	if i := l.top() + y; y >= 0 && y < l.bl.Paginator.PerPage && i < l.count() {
		return i
	}
	return -1
}

// page shows the next page (d > 0) or the previous one, for the mouse wheel.
func (l *list) page(d int) {
	if d > 0 {
		l.bl.NextPage()
	} else {
		l.bl.PrevPage()
	}
}

// resize fits the list to w×h. A new page size moves the bubbles cursor, so the item under it is kept.
func (l *list) resize(w, h int) {
	if l.bl.Width() != w || l.bl.Height() != h {
		cur := l.cur()
		l.bl.SetSize(w, h)
		l.bl.Select(cur)
	}
}

// view renders h rows, each exactly w cells wide, with the page dots under the items when there is more
// than one page. It draws a copy of the bubbles model, so drawing changes nothing; Update sizes the list
// (model.sizeLists).
func (l *list) view(h, w int, focused bool, hover int) []string {
	rows := make([]string, 0, h)
	if l.count() == 0 {
		if h > 0 {
			rows = append(rows, styles.Muted.Wrap(pad("  "+l.empty, w)))
		}
	} else {
		bl := l.bl
		bl.SetDelegate(rowDelegate{focused: focused, mark: l.mark, hover: hover})
		if bl.Paginator.TotalPages > w-4 {
			bl.Paginator.Type = paginator.Arabic
		}
		bl.Paginator.ActiveDot, bl.Paginator.InactiveDot = styles.Accent.Wrap("•"), styles.Faint.Wrap("•")
		for r := range strings.SplitSeq(bl.View(), "\n") {
			rows = append(rows, pad(r, w))
		}
	}
	for len(rows) < h {
		rows = append(rows, pad("", w))
	}
	return rows[:h]
}

// listItem is a list item: its label, which may carry styling but never a full reset.
type listItem string

func (r listItem) FilterValue() string { return ansi.Strip(string(r)) }

// rowDelegate draws one row. The cursor has a rail while the pane has focus and stays as a quiet row when
// it hasn't, so you can see where you were; item styling is dropped on highlighted rows so it can't cut
// the highlight short.
type rowDelegate struct {
	focused     bool
	mark, hover int // hover: the row under the mouse pointer, -1 for none
}

func (rowDelegate) Height() int                          { return 1 }
func (rowDelegate) Spacing() int                         { return 0 }
func (rowDelegate) Update(tea.Msg, *blist.Model) tea.Cmd { return nil }
func (d rowDelegate) Render(w io.Writer, m blist.Model, i int, it blist.Item) {
	label, width := string(it.(listItem)), m.Width()
	_, _ = io.WriteString(w, sidebarRow(label, width, i, m.Index(), d.mark, d.hover, d.focused))
}

func sidebarRow(label string, width, i, cur, mark, hover int, focused bool) string {
	prefix := "  "
	if i == mark && (i != cur || !focused) {
		prefix = styles.List.Here.Wrap("· ")
	}
	s := pad(prefix+label, width)
	switch {
	case i == cur && focused:
		s = styles.List.Rail + styles.List.Cursor.Wrap(ansi.Strip(pad(" "+label, width-1)))
	case i == cur && prefix != "  ": // also the open file
		s = pad(styles.List.Here.Wrap("· ")+label, width)
	case i == cur:
		s = styles.List.CursorBlur.Wrap(ansi.Strip(s))
	case i == hover:
		s = styles.List.CursorBlur.Wrap(ansi.Strip(s))
	case i == mark:
		s = styles.List.Here.Wrap(ansi.Strip(s))
	}
	return s
}

// scrollbar marks which of h rows hold the thumb; none when everything fits.
func scrollbar(top, total, h int) []bool {
	bar := make([]bool, h)
	if total <= h || h == 0 {
		return bar
	}
	size := max(h*h/total, 1)
	start := min(top*(h-size)/(total-h), h-size)
	for i := start; i < start+size; i++ {
		bar[i] = true
	}
	return bar
}

func pad(s string, w int) string {
	n := theme.Width(s)
	if n > w {
		s = ansi.Truncate(s, w, "…")
		n = theme.Width(s)
	}
	return s + strings.Repeat(" ", max(w-n, 0))
}
