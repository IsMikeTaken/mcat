package doc

import (
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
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

// loadTable sets a CSV or TSV file in columns. The first row is the header and stays on screen.
func (d *Doc) loadTable(src string, o Opts) error {
	delim := o.Delimiter
	switch {
	case delim != 0:
	case d.Format == FormatTSV:
		delim = '\t'
		src = strings.ReplaceAll(src, "    ", "\t") // tabs were expanded on the way in
	default:
		delim = delimiterOf(src)
	}
	if delim == '\t' {
		src = strings.ReplaceAll(src, "    ", "\t")
	}
	r := csv.NewReader(strings.NewReader(src))
	r.Comma, r.LazyQuotes, r.FieldsPerRecord = delim, true, -1
	var width []int
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		for i, cell := range record {
			record[i] = strings.ReplaceAll(cell, "\n", "⏎")
			if i == len(width) {
				width = append(width, 1)
			}
			width[i] = max(width[i], min(ansi.StringWidth(record[i]), maxColumn))
		}
		d.Records = append(d.Records, record)
	}
	if len(d.Records) == 0 {
		return nil
	}
	head := !o.NoHeader
	data := len(d.Records)
	if head {
		data--
	}
	gutter := 0
	if o.Numbers {
		gutter = len(strconv.Itoa(data))
	}
	margin := 1 + gutter
	if gutter > 0 {
		margin++
	}
	d.Gutter = margin
	full := margin
	for i, w := range width {
		if i > 0 {
			full += 3
		}
		d.Stops = append(d.Stops, full-margin)
		full += w
	}
	if full > o.Width {
		d.Wide = full
	}
	st := &o.Styles
	row := func(num string, record []string, style func(string) string) string {
		var b strings.Builder
		b.WriteString(" ")
		if gutter > 0 {
			b.WriteString(st.Faint.Wrap(strings.Repeat(" ", gutter-len(num))+num) + " ")
		}
		for i, w := range width {
			cell := ""
			if i < len(record) {
				cell = ansi.Truncate(record[i], w, "…")
			}
			if i > 0 {
				b.WriteString(st.Table.Rule.Wrap(" │ "))
			}
			pad := strings.Repeat(" ", w-ansi.StringWidth(cell))
			b.WriteString(style(cell) + pad)
		}
		return b.String()
	}
	plain := func(s string) string { return s }
	keep, all := matching(o.Filter), d.Records
	d.Records = nil
	for i, record := range all {
		num := i + 1
		if head {
			if num = i; i == 0 {
				rule := make([]string, len(width))
				for k, w := range width {
					rule[k] = strings.Repeat("─", w)
				}
				d.Lines = append(d.Lines, row("", record, st.Table.Head.Wrap),
					strings.Repeat(" ", margin)+st.Table.Rule.Wrap(strings.Join(rule, "─┼─")))
				d.src = append(d.src, strings.Join(record, " "), "")
				d.at = append(d.at, 0, 0)
				d.Records, d.Head = append(d.Records, record), 2
				continue
			}
		}
		text := strings.Join(record, " ")
		if keep != nil && !keep.MatchString(text) {
			continue
		}
		d.Records = append(d.Records, record)
		d.Lines = append(d.Lines, row(strconv.Itoa(num), record, plain))
		d.src = append(d.src, text)
		d.at = append(d.at, num)
	}
	d.finish()
	return nil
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
