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
	"github.com/alecthomas/chroma/v2/quick"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/yuin/goldmark/ast"

	"mark/internal/lru"
	"mark/internal/theme"
)

// A fenced code block is lifted out of the markdown before glamour runs and replaced by a placeholder line.
// Glamour then lays out the prose (indents, list items, quote bars) and we swap each placeholder for a box.
type codeBlock struct {
	lang, code string
}

var listMarker = regexp.MustCompile(`^\s*(\d+[.)]|[•*+-])?\s*`)

var boxBorder = lipgloss.RoundedBorder()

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
	ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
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
		blocks = append(blocks, codeBlock{strings.ToLower(lang), code.String()})
		last = end
		return ast.WalkSkipChildren, nil
	})
	b.Write(src[last:])
	return b.String(), blocks, tag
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

// drawn is a code block ready to frame: its label and its highlighted code or diagram.
type drawn struct{ label, body string }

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
	h.Write([]byte(src))
	key := h.Sum64()
	if d, hit := Drawings.Get(key); hit && d.src == src {
		return d.out, d.ok
	}
	d := drawing{src: src}
	func() {
		defer func() { recover() }() // a mermaid-ascii bug on odd input shows the source rather than crashing mark
		out, err := render.RenderDiagram(src, diagram.DefaultConfig())
		d.out, d.ok = out, err == nil && strings.TrimSpace(out) != ""
	}()
	Drawings.Put(key, d)
	return d.out, d.ok
}

// draw highlights the code or draws the diagram. It is the slow part of a box and doesn't depend on the
// width, so loadDoc runs it alongside glamour.
func (c codeBlock) draw(codeStyle, format string) drawn {
	label, body := c.lang, c.code
	switch {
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
		var hl strings.Builder
		if quick.Highlight(&hl, body, c.lang, format, codeStyle) == nil {
			body = hl.String()
		}
	default:
		label = "code"
	}
	return drawn{label, body}
}

// chromaFormat is the Chroma formatter for the terminal's colours: 256 unless it has fewer.
func chromaFormat(p termenv.Profile) string {
	switch p {
	case termenv.ANSI:
		return "terminal16"
	case termenv.Ascii:
		return "noop"
	}
	return "terminal256"
}

// drawAll draws every block on a pool of goroutines, one per CPU. Each result lands in its own slot.
// Once ctx is cancelled the remaining blocks are skipped.
func drawAll(ctx context.Context, blocks []codeBlock, codeStyle, format string) []drawn {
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
				out[i] = blocks[i].draw(codeStyle, format)
			}
		})
	}
	wg.Wait()
	return out
}

// dropBoxes replaces each placeholder line in glamour's output with its box, repeating the line's prefix.
func dropBoxes(lines []string, boxes []drawn, tag string, width int, st *theme.Styles) []string {
	out := make([]string, 0, len(lines))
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
		if strings.Trim(plain[:m[0]], " │") != "" { // glamour put it after a list item's text: keep the text, box below it
			out = append(out, prefix+theme.Reset)
			prefixW = ansi.StringWidth(listMarker.FindString(plain[:m[0]]))
			prefix = strings.Repeat(" ", prefixW)
		}
		for _, row := range boxes[i].box(max(width-prefixW, 12), st) {
			out = append(out, prefix+row+theme.Reset)
		}
	}
	return out
}

// box frames the drawn block in a rounded border w cells wide, its label set into the top edge.
func (d drawn) box(w int, st *theme.Styles) []string {
	label, body := d.label, d.body
	inner := w - 4 // border and one cell of padding on each side
	rows := strings.Split(strings.TrimRight(body, "\n"), "\n")
	for i, r := range rows {
		rows[i] = ansi.Truncate(r, inner, "…") // never wrap code: whitespace is meaning
	}
	label = ansi.Truncate(label, w-6, "…")
	top := st.CodeBorder.Wrap(boxBorder.TopLeft+boxBorder.Top) + " " + st.CodeLabel.Wrap(label) + " " +
		st.CodeBorder.Wrap(strings.Repeat(boxBorder.Top, max(w-5-ansi.StringWidth(label), 0))+boxBorder.TopRight)
	return append([]string{top}, strings.Split(st.CodeBox.Width(w-2).Render(strings.Join(rows, "\n")), "\n")...)
}
