package ui

import (
	"cmp"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/doc"
	"github.com/IsMikeTaken/mcat/internal/theme"
)

// mark is a highlighted cell range [from, to) on one line.
type mark struct {
	from, to int
	on, off  string
}

// paint applies sorted highlights in one pass over a styled line. Styling met inside a highlight is held back
// and replayed after it, so the highlight stays readable and the rest of the line keeps its style.
// Where highlights overlap, the earlier one owns the shared cells.
func paint(line string, marks []mark) string {
	if len(marks) == 0 {
		return line
	}
	var b, held strings.Builder
	var state byte
	var cur mark
	col, next, in := 0, 0, false
	for line != "" {
		seq, w, n, st := ansi.DecodeSequence(line, state, nil)
		state, line = st, line[n:]
		if w == 0 {
			if in {
				held.WriteString(seq)
			} else {
				b.WriteString(seq)
			}
			continue
		}
		if in && col >= cur.to {
			b.WriteString(cur.off + held.String())
			held.Reset()
			in = false
		}
		for next < len(marks) && marks[next].to <= col {
			next++
		}
		if !in && next < len(marks) && marks[next].from <= col {
			cur, in = marks[next], true
			next++
			b.WriteString(cur.on)
		}
		b.WriteString(seq)
		col += w
	}
	if in {
		b.WriteString(cur.off + held.String())
	}
	return b.String()
}

// docRow draws line i of the document w cells wide, with everything that is marked on it.
func (m *model) docRow(i, w int) string {
	if i >= len(m.doc.Lines) {
		return pad("", w)
	}
	at, onDoc := m.pointerAt()
	hover := onDoc && at.Line == i
	row := paint(m.doc.Lines[i], m.rowMarks(i, w, at, hover)) + theme.Reset
	if m.doc.Wide > 0 {
		row = m.panned(row, i, w)
	}
	row = pad(row, w)
	if m.flash != nil {
		row = m.frame(row, i, w)
	}
	if hover {
		row = m.offerCopy(row, i, w)
	}
	return row
}

// rowMarks are the highlights on line i, from left to right: the selection, the link under the pointer, the
// copied block, the picked link and the matches.
func (m *model) rowMarks(i, w int, at doc.Pos, hover bool) []mark {
	var marks []mark
	add := func(from, to int, s theme.SGR) { marks = append(marks, mark{from, to, s.On, s.Off}) }
	if from, to, ok := m.selectedOn(i, w); ok {
		add(from, to, styles.Doc.Selection)
	}
	if l := m.doc.LinkAt(at); hover && l != nil {
		add(l.Start, l.End, underline)
	}
	if b := m.flash; b != nil && i >= b.From && i < b.To {
		add(b.Col, b.Col+b.Width, styles.Doc.Selection)
	}
	if m.link >= 0 && m.doc.Links[m.link].Line == i {
		add(m.doc.Links[m.link].Start, m.doc.Links[m.link].End, styles.Doc.Link)
	}
	m.matches.EachAt(i, func(j int, span doc.Span) {
		if j == m.match {
			add(span.Start, span.End, styles.Doc.Current)
		} else {
			add(span.Start, span.End, styles.Doc.Match)
		}
	})
	slices.SortStableFunc(marks, func(a, b mark) int { return cmp.Compare(a.from, b.from) })
	return marks
}

// selectedOn is the part of line i that is selected, if any.
func (m *model) selectedOn(i, w int) (from, to int, ok bool) {
	a, b := m.selA, m.selB
	if b.Line < a.Line || b.Line == a.Line && b.Col < a.Col {
		a, b = b, a
	}
	if !m.selected || i < a.Line || i > b.Line {
		return 0, 0, false
	}
	to = w
	if i == a.Line {
		from = a.Col
	}
	if i == b.Line {
		to = b.Col + 1
	}
	return from, to, true
}

// offerCopy says on a code block's label row that a click copies the block.
func (m *model) offerCopy(row string, i, w int) string {
	const note = " click to copy "
	for _, b := range m.doc.Blocks {
		if b.From == i && b.Width > len(note)+12 && b.Col+b.Width <= w {
			row = splice(row, b.Col+b.Width-len(note)-1, styles.Faint.Wrap(note))
		}
	}
	return row
}

// panned is row i of a wide document: its gutter stays, the rest is moved left by xoff, and a mark says
// the line goes on.
func (m *model) panned(row string, i, w int) string {
	g := m.doc.Gutter
	if g >= w || m.isLabel(i) {
		return ansi.Truncate(row, w, "")
	}
	out := ansi.Cut(row, g+m.xoff, m.xoff+w)
	if n := w - g - ansi.StringWidth(out); n > 0 && m.xoff > 0 && len(m.doc.Blocks) > 0 {
		out += styles.Code.Bg.Wrap(strings.Repeat(" ", n)) // the code surface runs to the edge
	}
	if ansi.StringWidth(strings.TrimRight(m.doc.Plain[i], " ")) > m.xoff+w {
		out = ansi.Truncate(out, w-g-1, "") + theme.Reset + styles.Faint.Wrap("›")
	}
	return ansi.Truncate(row, g, "") + out + theme.Reset
}

// isLabel reports whether row i is a code block's label.
func (m *model) isLabel(i int) bool {
	return slices.ContainsFunc(m.doc.Blocks, func(b doc.Block) bool { return b.From == i })
}

// frame draws an accent border around the copied code block over row i, without moving anything: the
// sides over the box's rail and its last padding cell, the top and bottom on the blank rows around it.
func (m *model) frame(row string, i, w int) string {
	b, e := m.flash, styles.Overlay.Edge
	switch right := b.Col + b.Width - 1; {
	case i >= b.From && i < b.To:
		row = splice(row, b.Col, e.Wrap("│"))
		if right < w {
			row = splice(row, right, e.Wrap("│"))
		}
	case (i == b.From-1 || i == b.To) && strings.TrimSpace(m.doc.Plain[i]) == "":
		l, r := "╭", "╮"
		if i == b.To {
			l, r = "╰", "╯"
		}
		row = ansi.Truncate(splice(row, b.Col, e.Wrap(l+strings.Repeat("─", max(b.Width-2, 0))+r)), w, "")
	}
	return row
}

// splice sets s over line at cell x, keeping the styling on both sides.
func splice(line string, x int, s string) string {
	return ansi.Truncate(line, x, "") + theme.Reset + s + ansi.TruncateLeft(line, x+ansi.StringWidth(s), "")
}

// underline marks the link under the mouse pointer.
var underline = theme.SGR{On: "\x1b[4m", Off: "\x1b[24m"}
