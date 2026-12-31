package doc

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Focus is one part of a document on its own and never cut: the code block, diagram or table at or after
// row, or the record on it. ok is false when there is nothing of the sort.
func (d *Doc) Focus(row int, o Opts) (*Doc, bool) {
	f := &Doc{Path: d.Path, Format: FormatCode}
	var label, code string
	var rows []string
	switch {
	case d.Records != nil:
		row = max(row, d.Head)
		code = d.Record(row)
		label, rows = "record "+strconv.Itoa(d.LineAt(row)), strings.Split(strings.TrimRight(code, "\n"), "\n")
	case d.Format == FormatJSONL && d.at != nil:
		n := d.LineAt(max(row, 1))
		if n < 1 || n > len(d.src) {
			return nil, false
		}
		var b bytes.Buffer
		if code = d.src[n-1]; json.Indent(&b, []byte(code), "", "  ") != nil {
			b.WriteString(code)
		}
		label, rows = "event "+strconv.Itoa(n), highlighted(strings.Split(clean(b.String()), "\n"), lexers.Get("json"), o.Styles.Syntax)
	case d.at != nil:
		return nil, false // the whole file is one block already
	default:
		var block *Block
		for _, list := range [][]Block{d.Blocks, d.Tables} {
			for i := range list {
				if list[i].To > row && (block == nil || list[i].From < block.From) {
					block = &list[i]
				}
			}
		}
		if block == nil {
			return nil, false
		}
		label, code = block.Lang, block.Code
		if label == "table" {
			rows = setTable(code, o)
			return f, f.table(rows, code)
		}
		drawn := codeBlock{lang: label, code: clean(code)}.draw(o.Styles.Syntax)
		label, rows = drawn.label, strings.Split(strings.TrimRight(drawn.body, "\n"), "\n")
	}
	if len(rows) == 0 {
		return nil, false
	}
	f.frame(label, rows, nil, o)
	f.Blocks = []Block{{From: 0, To: len(f.Lines), Width: o.Width, Lang: label, Code: code}}
	f.finish()
	return f, true
}

// setTable renders a markdown table as wide as its content.
func setTable(src string, o Opts) []string {
	root := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader([]byte(src)))
	var rows []string
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := n.(*east.Table); ok && entering {
			rows = liftTable(t, []byte(src)).render(1<<12, &o.Styles)
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return rows
}

// table makes rendered table rows the whole document, the header staying on screen.
func (d *Doc) table(rows []string, code string) bool {
	if len(rows) == 0 {
		return false
	}
	for _, r := range rows {
		d.Lines = append(d.Lines, " "+r)
	}
	d.finish()
	for _, p := range d.Plain {
		d.Wide = max(d.Wide, ansi.StringWidth(strings.TrimRight(p, " ")))
	}
	d.Gutter, d.Head = 1, 2
	d.src = strings.Split(code, "\n")
	return true
}
