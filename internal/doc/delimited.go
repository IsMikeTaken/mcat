package doc

import (
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/theme"
)

// maxColumn is the widest a table column is shown; the record view has the whole value.
const maxColumn = 40

// delimiterOf guesses the separator from the first line.
func delimiterOf(src string) rune {
	first, _, _ := strings.Cut(src, "\n")
	best, count := ',', strings.Count(first, ",")
	for _, d := range []rune{';', '\t', '|'} {
		if n := strings.Count(first, string(d)); n > count {
			best, count = d, n
		}
	}
	return best
}

// loadTable sets a CSV or TSV file in columns. The first row is the header and stays on screen. src is the
// text as written: a tab can be what separates the cells.
func (d *Doc) loadTable(src string, o Opts) error {
	delim := o.Delimiter
	switch {
	case delim != 0:
	case d.Format == FormatTSV:
		delim = '\t'
	default:
		delim = delimiterOf(src)
	}
	records, width, err := readRecords(src, delim)
	if err != nil || len(records) == 0 {
		return err
	}
	g := grid{width: width, st: &o.Styles}
	first := 0 // the first row of data
	if !o.NoHeader {
		first = 1
	}
	if o.Numbers {
		g.gutter = len(strconv.Itoa(len(records) - first))
	}
	d.Gutter = g.margin()
	d.Stops, d.Wide = g.stops()
	if d.Wide <= o.Width {
		d.Wide = 0
	}
	if first == 1 {
		head := records[0]
		d.Lines = append(d.Lines, g.row("", head, o.Styles.Table.Head.Wrap), g.rule())
		d.src = append(d.src, strings.Join(head, " "), "")
		d.at = append(d.at, 0, 0)
		d.Records, d.Head = append(d.Records, head), 2
	}
	keep := matching(o.Filter)
	plain := func(s string) string { return s }
	for i, record := range records[first:] {
		text := strings.Join(record, " ")
		if keep != nil && !keep.MatchString(text) {
			continue
		}
		d.Records = append(d.Records, record)
		d.Lines = append(d.Lines, g.row(strconv.Itoa(i+1), record, plain))
		d.src = append(d.src, text)
		d.at = append(d.at, i+1)
	}
	d.finish()
	return nil
}

// readRecords reads every row, its cells safe to show on one line, and the width each column gets.
func readRecords(src string, delim rune) (records [][]string, width []int, err error) {
	r := csv.NewReader(strings.NewReader(src))
	r.Comma, r.LazyQuotes, r.FieldsPerRecord = delim, true, -1
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			return records, width, nil
		}
		if err != nil {
			return nil, nil, err
		}
		for i, cell := range record {
			record[i] = strings.ReplaceAll(clean(cell), "\n", "⏎")
			if i == len(width) {
				width = append(width, 1)
			}
			width[i] = max(width[i], min(ansi.StringWidth(record[i]), maxColumn))
		}
		records = append(records, record)
	}
}

// grid draws the rows of a table.
type grid struct {
	width  []int // of each column
	gutter int   // the width of the row numbers, 0 for none
	st     *theme.Styles
}

// margin is what comes before the first column: a space, and the row number with one after it.
func (g grid) margin() int {
	if g.gutter == 0 {
		return 1
	}
	return g.gutter + 2
}

// stops is where each column starts, counted from the margin, and the width of a whole row.
func (g grid) stops() (stops []int, full int) {
	full = g.margin()
	for i, w := range g.width {
		if i > 0 {
			full += 3 // " │ "
		}
		stops = append(stops, full-g.margin())
		full += w
	}
	return stops, full
}

func (g grid) row(num string, record []string, style func(string) string) string {
	var b strings.Builder
	b.WriteString(" ")
	if g.gutter > 0 {
		b.WriteString(g.st.Faint.Wrap(strings.Repeat(" ", g.gutter-len(num))+num) + " ")
	}
	for i, w := range g.width {
		cell := ""
		if i < len(record) {
			cell = ansi.Truncate(record[i], w, "…")
		}
		if i > 0 {
			b.WriteString(g.st.Table.Rule.Wrap(" │ "))
		}
		b.WriteString(style(cell) + strings.Repeat(" ", w-ansi.StringWidth(cell)))
	}
	return b.String()
}

// rule is the line below the header.
func (g grid) rule() string {
	parts := make([]string, len(g.width))
	for i, w := range g.width {
		parts[i] = strings.Repeat("─", w)
	}
	return strings.Repeat(" ", g.margin()) + g.st.Table.Rule.Wrap(strings.Join(parts, "─┼─"))
}

// Record is row n of a table (as shown, 0 the first) as "name: value" lines, for the record view.
func (d *Doc) Record(row int) string {
	n := row
	var names []string
	if d.Head > 0 {
		names, n = d.Records[0], max(row-d.Head, 0)+1
	}
	if n < 0 || n >= len(d.Records) {
		return ""
	}
	var b strings.Builder
	for i, v := range d.Records[n] {
		name := "column " + strconv.Itoa(i+1)
		if i < len(names) && names[i] != "" {
			name = names[i]
		}
		b.WriteString(name + ": " + strings.ReplaceAll(v, "⏎", "\n  ") + "\n")
	}
	return b.String()
}
