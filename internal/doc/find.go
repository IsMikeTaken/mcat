package doc

import (
	"context"
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Matches indexes text hits by row. Cell spans are calculated for the rows the viewer draws.
type Matches struct {
	doc   *Doc
	query string
	rows  []matchRow
	code  []Span
}

type matchRow struct{ line, end int }

// Search finds all case-insensitive occurrences of query in the rendered plain lines.
func (d *Doc) Search(ctx context.Context, query string) Matches {
	query = strings.ToLower(query)
	r := Matches{doc: d, query: query}
	if query == "" {
		return r
	}
	end := 0
	for line, row := range d.lower {
		if ctx.Err() != nil {
			return Matches{}
		}
		if n := strings.Count(row, query); n > 0 {
			end += n
			r.rows = append(r.rows, matchRow{line, end})
		}
	}
	return r
}

// SearchCode finds all source-line matches of pattern inside fenced code blocks.
func (d *Doc) SearchCode(ctx context.Context, pattern string) Matches {
	if ctx.Err() != nil {
		return Matches{}
	}
	return Matches{code: d.findCode(ctx, pattern)}
}

// Count returns the total number of matches.
func (r Matches) Count() int {
	if len(r.rows) > 0 {
		return r.rows[len(r.rows)-1].end
	}
	return len(r.code)
}

// Line returns the document line number for the match at index.
func (r Matches) Line(index int) int {
	if r.code != nil {
		return r.code[index].Line
	}
	return r.rows[sort.Search(len(r.rows), func(i int) bool { return r.rows[i].end > index })].line
}

func (r Matches) rowAt(line int) int {
	return sort.Search(len(r.rows), func(i int) bool { return r.rows[i].line >= line })
}

// FirstAtOrAfter returns the index of the first match on or after line.
func (r Matches) FirstAtOrAfter(line int) int {
	if r.code != nil {
		return sort.Search(len(r.code), func(i int) bool { return r.code[i].Line >= line })
	}
	if i := r.rowAt(line); i > 0 {
		return r.rows[i-1].end
	}
	return 0
}

// EachAt calls visit for every match on line.
func (r Matches) EachAt(line int, visit func(int, Span)) {
	index := r.FirstAtOrAfter(line)
	if r.code != nil {
		for ; index < len(r.code) && r.code[index].Line == line; index++ {
			visit(index, r.code[index])
		}
		return
	}
	i := r.rowAt(line)
	if i == len(r.rows) || r.rows[i].line != line {
		return
	}
	row := r.doc.lower[line]
	ascii := true
	for i := 0; i < len(row); i++ {
		if row[i] < ' ' || row[i] > '~' {
			ascii = false
			break
		}
	}
	for off := 0; index < r.rows[i].end; index++ {
		start := off + strings.Index(row[off:], r.query)
		end := start + len(r.query)
		left, right := start, end
		if !ascii {
			left, right = ansi.StringWidth(row[:start]), ansi.StringWidth(row[:end])
		}
		visit(index, Span{line, left, right})
		off = end
	}
}
