package main

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"

	"mark2/internal/theme"
)

// A table is lifted out like a fenced code block, because glamour's tables can't be styled by row or
// given a coloured rule. mark2 sets them as a technical journal would: a bold header, one rule under
// it broken at the gutters, columns apart by space alone, numbers aligned as the source says.

// tableBlock is a lifted table: rows[0] is the header. Cells keep their inline code, emphasis and links
// as pieces, styled when the table is set at a width.
type tableBlock struct {
	align []east.Alignment
	rows  [][]cell
}

type cell []piece

type piece struct {
	text string
	kind pieceKind
}

type pieceKind int

const (
	inPlain pieceKind = iota
	inCode
	inStrong
	inEmph
	inLink
)

const tableGap = "  " // between columns

// liftTable reads a parsed table into rows of cells.
func liftTable(t *east.Table, src []byte) tableBlock {
	tb := tableBlock{align: t.Alignments}
	for r := t.FirstChild(); r != nil; r = r.NextSibling() {
		var row []cell
		for c := r.FirstChild(); c != nil; c = c.NextSibling() {
			var cl cell
			pieces(c, src, inPlain, &cl)
			row = append(row, cl)
		}
		tb.rows = append(tb.rows, row)
	}
	return tb
}

// pieces appends n's text to out, each run marked with the inline style it sits in.
func pieces(n ast.Node, src []byte, kind pieceKind, out *cell) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Text:
			*out = append(*out, piece{string(c.Segment.Value(src)), kind})
			if c.SoftLineBreak() {
				*out = append(*out, piece{" ", kind})
			}
		case *ast.String:
			*out = append(*out, piece{string(c.Value), kind})
		case *ast.CodeSpan:
			*out = append(*out, piece{string(c.Text(src)), inCode})
		case *ast.Emphasis:
			k := inEmph
			if c.Level > 1 {
				k = inStrong
			}
			pieces(c, src, k, out)
		case *ast.Link:
			pieces(c, src, inLink, out)
		case *ast.AutoLink:
			*out = append(*out, piece{string(c.URL(src)), inLink})
		default:
			pieces(c, src, kind, out)
		}
	}
}

func (c cell) text() string {
	var b strings.Builder
	for _, p := range c {
		b.WriteString(p.text)
	}
	return b.String()
}

func (c cell) styled(st *theme.Styles) string {
	var b strings.Builder
	for _, p := range c {
		b.WriteString([...]theme.SGR{inPlain: st.Text, inCode: st.Table.Code, inStrong: st.Table.Strong, inEmph: st.Table.Emph, inLink: st.Table.Link}[p.kind].Wrap(p.text))
	}
	return b.String()
}

// widths fits the columns into w: each as wide as its widest cell, then the widest shrunk a cell at a
// time until the table fits or every column is down to minCol (or its own width, if narrower).
func (t tableBlock) widths(w int) []int {
	const minCol = 8
	n := len(t.align)
	ws, floor := make([]int, n), make([]int, n)
	for _, row := range t.rows {
		for c := range min(len(row), n) {
			ws[c] = max(ws[c], ansi.StringWidth(row[c].text()))
		}
	}
	total := len(tableGap) * max(n-1, 0)
	for c := range ws {
		ws[c] = max(ws[c], 1)
		floor[c] = min(ws[c], minCol)
		total += ws[c]
	}
	for total > w {
		widest := -1
		for c := range ws {
			if ws[c] > floor[c] && (widest < 0 || ws[c] > ws[widest]) {
				widest = c
			}
		}
		if widest < 0 {
			break // as narrow as it goes: rows are cut at the edge below
		}
		ws[widest]--
		total--
	}
	return ws
}

// render sets the table w cells wide.
func (t tableBlock) render(w int, st *theme.Styles) []string {
	ws := t.widths(w)
	var out []string
	for r, row := range t.rows {
		cells := make([][]string, len(ws))
		h := 1
		for c := range ws {
			s := ""
			if c < len(row) {
				s = row[c].styled(st)
				if r == 0 {
					s = st.Table.Head.Wrap(row[c].text())
				}
			}
			cells[c] = carry(strings.Split(ansi.Wrap(s, ws[c], ""), "\n"))
			h = max(h, len(cells[c]))
		}
		for i := range h {
			parts := make([]string, len(ws))
			for c, lines := range cells {
				l := ""
				if i < len(lines) {
					l = lines[i]
				}
				parts[c] = align(l+theme.Reset, ws[c], t.align[c]) // reset first: padding never takes a cell's background
			}
			out = append(out, ansi.Truncate(strings.Join(parts, tableGap), w, "›"))
		}
		if r == 0 {
			rules := make([]string, len(ws))
			for c, cw := range ws {
				rules[c] = st.Table.Rule.Wrap(strings.Repeat("─", cw))
			}
			out = append(out, ansi.Truncate(strings.Join(rules, tableGap), w, ""))
		}
	}
	return out
}

// carry starts each wrapped line in the style the line before it ended in, so a styled run that wraps
// keeps its style on the next line.
func carry(lines []string) []string {
	open := ""
	for i, l := range lines {
		lines[i] = open + l
		for _, seq := range sgrSeq.FindAllString(l, -1) {
			if seq == "\x1b[m" || seq == "\x1b[0m" {
				open = ""
			} else {
				open += seq
			}
		}
	}
	return lines
}

var sgrSeq = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

// align pads s to w cells as the column asks: right for numbers, centred, or left.
func align(s string, w int, a east.Alignment) string {
	gap := max(w-ansi.StringWidth(s), 0)
	switch a {
	case east.AlignRight:
		return strings.Repeat(" ", gap) + s
	case east.AlignCenter:
		return strings.Repeat(" ", gap/2) + s + strings.Repeat(" ", gap-gap/2)
	}
	return s + strings.Repeat(" ", gap)
}
