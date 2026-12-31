package doc

import (
	"bytes"
	"context"
	"fmt"
	"hash/fnv"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/AlexanderGrooff/mermaid-ascii/pkg/diagram"
	"github.com/AlexanderGrooff/mermaid-ascii/pkg/render"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"github.com/IsMikeTaken/mcat/internal/lru"
	"github.com/IsMikeTaken/mcat/internal/theme"
)

// A fenced code block is lifted out of the markdown before glamour runs and replaced by a placeholder line.
// Glamour then lays out the prose (indents, list items, quote bars) and we swap each placeholder for a box.
type codeBlock struct {
	lang, code string
	table      *tableBlock    // a lifted table instead of code
	segs       *text.Segments // where the code sits in the source, to copy it with its tabs (rawCode)
}

var (
	diagramStrokes = regexp.MustCompile(`[─-╿▲▶▼◀◄►]+`)
	listMarker     = regexp.MustCompile(`^\s*(\d+[.)]|[•*+-])?\s*`)
	tablePrefix    = regexp.MustCompile(`^[ \t>]*`) // a table's indent and quote markers
)

// drawable lists the mermaid types mermaid-ascii can draw. It reads anything else as a flowchart and draws
// nonsense, so other types are shown as source.
var drawable = map[string]bool{"graph": true, "flowchart": true, "sequenceDiagram": true, "erDiagram": true}

// mermaidKind is the diagram type: the first word after any front matter and comments.
func mermaidKind(src string) string {
	src, _ = diagram.StripFrontmatter(src)
	for l := range strings.SplitSeq(src, "\n") {
		if f := strings.Fields(l); len(f) > 0 && !strings.HasPrefix(f[0], "%%") {
			return f[0]
		}
	}
	return "empty"
}

const defaultTag = "MARKCODEBLOCK"

var defaultPlaceholder = regexp.MustCompile(defaultTag + `(\d+)X`)

// liftCodeBlocks returns src with every fenced code block replaced by a placeholder paragraph, plus the blocks
// and the tag the placeholders are made of: MARKCODEBLOCK, made longer until src doesn't contain it, so no
// text in the document can be taken for a placeholder.
func liftCodeBlocks(root ast.Node, src []byte) (md string, blocks []codeBlock, tag string) {
	tag = defaultTag
	for bytes.Contains(src, []byte(tag)) {
		tag = "MARK" + tag
	}
	var b strings.Builder
	last := 0
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := n.(*east.Table); ok && entering {
			start, end := tableRange(t, src)
			if start < last || start < 0 {
				return ast.WalkSkipChildren, nil
			}
			prefix := tablePrefix.FindString(string(src[start:end]))
			tb := liftTable(t, src)
			var source strings.Builder // the table without its quote markers and indent, for the focus view
			for l := range strings.SplitSeq(string(src[start:end]), "\n") {
				source.WriteString(strings.TrimPrefix(l, tablePrefix.FindString(l)) + "\n")
			}
			fmt.Fprintf(&b, "%s%s\n%s\n%s%s%dX\n%s\n", src[last:start], prefix, prefix, prefix, tag, len(blocks), prefix)
			blocks = append(blocks, codeBlock{lang: "table", table: &tb, code: source.String()})
			last = end
			return ast.WalkSkipChildren, nil
		}
		f, ok := n.(*ast.FencedCodeBlock)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		start, end := fenceRange(f, src)
		if start < last { // empty fence without a language: nothing to anchor on, leave it to glamour
			return ast.WalkSkipChildren, nil
		}
		var code strings.Builder
		for i := range f.Lines().Len() {
			seg := f.Lines().At(i)
			code.Write(seg.Value(src))
		}
		lang := ""
		if f.Info != nil {
			lang, _, _ = strings.Cut(strings.TrimSpace(string(f.Info.Segment.Value(src))), " ")
		}
		// keep the fence's indent / quote marker so the placeholder stays inside its list item or quote,
		// with blank lines so it never merges into the neighbouring paragraphs
		line := string(src[start:end])
		prefix := line[:strings.IndexAny(line, "`~")]
		fmt.Fprintf(&b, "%s%s\n%s\n%s%s%dX\n%s\n", src[last:start], prefix, prefix, prefix, tag, len(blocks), prefix)
		blocks = append(blocks, codeBlock{lang: strings.ToLower(lang), code: code.String(), segs: f.Lines()})
		last = end
		return ast.WalkSkipChildren, nil
	})
	b.Write(src[last:])
	return b.String(), blocks, tag
}

// tableRange returns the byte range of a table's lines, header through last row; -1 when it has no text.
func tableRange(t *east.Table, src []byte) (start, end int) {
	start, end = -1, -1
	for r := t.FirstChild(); r != nil; r = r.NextSibling() {
		for c := r.FirstChild(); c != nil; c = c.NextSibling() {
			if c.Lines().Len() == 0 {
				continue
			}
			seg := c.Lines().At(0)
			if start < 0 {
				start = lineStart(src, seg.Start)
			}
			end = lineEnd(src, seg.Stop)
		}
	}
	return start, end
}

// fenceRange returns the byte range from the opening fence line through the closing fence line.
func fenceRange(f *ast.FencedCodeBlock, src []byte) (start, end int) {
	lines := f.Lines()
	switch {
	case f.Info != nil:
		start = lineStart(src, f.Info.Segment.Start)
	case lines.Len() > 0:
		start = lineStart(src, lineStart(src, lines.At(0).Start)-1)
	default:
		return -1, -1
	}
	end = lineEnd(src, start)
	if lines.Len() > 0 {
		end = lines.At(lines.Len() - 1).Stop
	}
	if next := lineEnd(src, end); end < len(src) { // include the closing fence, if there is one
		if t := strings.TrimLeft(string(src[end:next]), " \t>"); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			end = next
		}
	}
	return start, end
}

func lineStart(src []byte, i int) int {
	for i > 0 && src[i-1] != '\n' {
		i--
	}
	return max(i, 0)
}

// lineEnd returns the index just past the newline ending the line at i.
func lineEnd(src []byte, i int) int {
	for i < len(src) && src[i] != '\n' {
		i++
	}
	return min(i+1, len(src))
}

// drawn is a code block ready to frame: its label and its highlighted code or diagram, or a table.
type drawn struct {
	label, body string
	table       *tableBlock
	uncut       bool // long rows run past the width, to be panned over
}

// drawing is a cached mermaid drawing. src is kept to tell a hash collision from a hit.
type drawing struct {
	src, out string
	ok       bool
}

// Drawings remembers mermaid drawings by source. Drawing is the slowest part of a box (mermaid-ascii compiles
// its regexps for every diagram) and depends on neither theme nor width, so re-renders after a theme step
// or resize skip it.
var Drawings = lru.New[uint64, drawing](256)

// drawMermaid draws src as text; ok is false when mermaid-ascii can't, and the source is shown instead.
func drawMermaid(src string) (string, bool) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(src))
	key := h.Sum64()
	if d, hit := Drawings.Get(key); hit && d.src == src {
		return d.out, d.ok
	}
	d := drawing{src: src}
	func() {
		defer func() { _ = recover() }() // a mermaid-ascii bug on odd input shows the source rather than crashing mcat
		config := diagram.DefaultConfig()
		config.BoxBorderPadding = 0
		config.PaddingBetweenY = 2
		out, err := render.RenderDiagram(src, config)
		d.out, d.ok = out, err == nil && strings.TrimSpace(out) != ""
	}()
	Drawings.Put(key, d)
	return d.out, d.ok
}

// draw highlights the code or draws the diagram. It is the slow part of a box and doesn't depend on the
// width, so loadDoc runs it alongside glamour.
func (c codeBlock) draw(syntax *chroma.Style) drawn {
	label, body := c.lang, c.code
	switch {
	case c.table != nil:
		return drawn{label: label, table: c.table}
	case c.lang == "mermaid":
		kind := mermaidKind(body)
		if !drawable[kind] {
			label = "mermaid · " + kind // shown as source
		} else if out, ok := drawMermaid(body); ok {
			body = out
		} else {
			label = "mermaid · source"
		}
	case c.lang != "":
		if hl, ok := highlight(body, c.lang, syntax); ok {
			body = hl
		}
	default:
		label = "code"
	}
	return drawn{label: label, body: body}
}

// drawAll draws every block on a pool of goroutines, one per CPU. Each result lands in its own slot.
// Once ctx is cancelled the remaining blocks are skipped.
func drawAll(ctx context.Context, blocks []codeBlock, syntax *chroma.Style) []drawn {
	out := make([]drawn, len(blocks))
	next := make(chan int, len(blocks))
	for i := range blocks {
		next <- i
	}
	close(next)
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(blocks)) {
		wg.Go(func() {
			for i := range next {
				if ctx.Err() != nil {
					continue
				}
				out[i] = blocks[i].draw(syntax)
			}
		})
	}
	wg.Wait()
	return out
}

// dropBoxes replaces each placeholder line in glamour's output with its box, repeating the line's prefix.
// at holds each box's rows [from, to) in the output, its left column and its width.
func dropBoxes(lines []string, boxes []drawn, tag string, width int, st *theme.Styles) (out []string, at [][4]int) {
	out = make([]string, 0, len(lines))
	at = make([][4]int, len(boxes))
	placeholder := defaultPlaceholder
	if tag != defaultTag { // the document contains the default tag: compiled for this one
		placeholder = regexp.MustCompile(tag + `(\d+)X`)
	}
	for _, l := range lines {
		if !strings.Contains(l, tag) { // most lines: skip the strip and the regexp
			out = append(out, l)
			continue
		}
		plain := ansi.Strip(l)
		m := placeholder.FindStringSubmatchIndex(plain)
		if m == nil {
			out = append(out, l)
			continue
		}
		i, err := strconv.Atoi(plain[m[2]:m[3]])
		if err != nil || i >= len(boxes) { // never: the tag is unique; kept as text rather than a crash
			out = append(out, l)
			continue
		}
		prefixW := ansi.StringWidth(plain[:m[0]])
		prefix := ansi.Truncate(l, prefixW, "")
		if strings.Trim(plain[:m[0]], " │▎") != "" { // glamour put it after a list item's text: keep the text, box below it
			out = append(out, prefix+theme.Reset)
			prefixW = ansi.StringWidth(listMarker.FindString(plain[:m[0]]))
			prefix = strings.Repeat(" ", prefixW)
		}
		from, w := len(out), max(width-prefixW, 12)
		for _, row := range boxes[i].box(w, st) {
			out = append(out, prefix+row+theme.Reset)
		}
		at[i] = [4]int{from, len(out), prefixW, w}
	}
	return out, at
}

// highlight colours code in 24-bit colour; Bubble Tea brings it down to what the terminal shows.
// It is quick.Highlight with a style value rather than a registered name.
func highlight(code, lang string, syntax *chroma.Style) (string, bool) {
	l := lexers.Get(lang)
	if l == nil {
		l = lexers.Analyse(code)
	}
	return highlightLexer(code, l, syntax)
}

func highlightLexer(source string, lexer chroma.Lexer, syntax *chroma.Style) (highlighted string, ok bool) {
	if lexer == nil || syntax == nil {
		return "", false
	}
	defer func() {
		if recover() != nil { // a lexer panic on odd input falls back to unhighlighted source
			highlighted, ok = "", false
		}
	}()
	tokens, err := chroma.Coalesce(lexer).Tokenise(nil, source)
	if err != nil {
		return "", false
	}
	var buf strings.Builder
	if formatters.TTY16m.Format(&buf, syntax, tokens) != nil {
		return "", false
	}
	return buf.String(), true
}

// box sets the drawn block on the code surface, w cells wide: a rail on the left, the label on the
// first row, then the code. A diagram keeps the terminal's background so its lines stay crisp.
func (d drawn) box(w int, st *theme.Styles) []string {
	if d.table != nil {
		return d.table.render(w, st)
	}
	bg := st.Code.Bg
	if strings.HasPrefix(d.label, "mermaid") {
		bg = theme.SGR{}
	}
	inner := max(w-3, 1) // rail, a cell of padding each side
	rows := strings.Split(strings.TrimRight(d.body, "\n"), "\n")
	out := make([]string, 0, len(rows)+1)
	row := func(s string) string {
		if !d.uncut {
			s = ansi.Truncate(s, inner, "›") // never wrap code: whitespace is meaning
		}
		if bg.On != "" {
			s = strings.ReplaceAll(s, "\x1b[0m", "\x1b[0m"+bg.On) // chroma resets after every token
		}
		return st.Code.Rail.Wrap("▎") + bg.On + " " + s + theme.Reset + bg.On + strings.Repeat(" ", max(inner-ansi.StringWidth(s), 0)+1) + theme.Reset
	}
	out = append(out, row(st.Code.Label.Wrap(d.label)+bg.On))
	for _, r := range rows {
		if d.label == "mermaid" {
			r = diagramStrokes.ReplaceAllStringFunc(r, st.Section.Wrap)
		}
		out = append(out, row(r))
	}
	return out
}
