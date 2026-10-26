package main

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/ansi"
	glamourstyles "github.com/charmbracelet/glamour/styles"
	"github.com/muesli/termenv"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Glamour renders a document's top-level blocks one after another into the document frame. Each
// block's output depends only on the block itself and on whether it is the first in the document. So a
// long document is parsed once, its top-level blocks are split into pieces, the pieces are rendered in
// parallel, and the outputs are joined: the same bytes as one glamour render (TestChunkedRender).

var (
	chunkMin = 16 << 10 // shorter markdown renders in one piece: splitting costs more than it saves
	chunkMax = 4        // pieces at most
)

// renderMarkdown renders md exactly as glamour.TermRenderer does with the named standard style and colour
// profile, in parallel pieces when md is long enough and can be split safely, otherwise in one piece.
func renderMarkdown(md, style string, width int, prof termenv.Profile) (string, error) {
	if len(md) >= chunkMin {
		if out, ok := renderChunked([]byte(md), style, width, min(chunkMax, runtime.GOMAXPROCS(0)), prof); ok {
			return out, nil
		}
	}
	r, err := glamour.NewTermRenderer(glamour.WithStandardStyle(style), glamour.WithWordWrap(width), glamour.WithColorProfile(prof))
	if err != nil {
		return "", err
	}
	return r.Render(md)
}

// renderChunked renders src in up to n pieces. ok is false when it can't be split safely or a piece
// fails, and the caller renders it in one piece.
func renderChunked(src []byte, style string, width, n int, prof termenv.Profile) (out string, ok bool) {
	cfg, found := glamourstyles.DefaultStyles[style]
	if !found {
		return "", false
	}
	// the joining below strips the document frame, BlockPrefix and BlockSuffix, written unstyled; a
	// Prefix or Suffix would sit inside the margin of every piece instead of once
	frame := cfg.Document
	if frame.Prefix != "" || frame.Suffix != "" {
		return "", false
	}
	blocks := topBlocks(newMarkdown().Parser().Parse(text.NewReader(src))) // link references resolve here, once
	cuts := pickCuts(blocks, len(src), n)
	if len(cuts) == 0 {
		return "", false
	}
	return renderPieces(src, cfg, width, piecesAt(blocks, cuts), prof)
}

// renderPieces renders each document on its own goroutine with its own renderer and joins the outputs
// inside one document frame.
func renderPieces(src []byte, cfg *ansi.StyleConfig, width int, pieces []*ast.Document, prof termenv.Profile) (string, bool) {
	frame := cfg.Document
	outs := make([]string, len(pieces))
	var wg sync.WaitGroup
	for i, doc := range pieces {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { recover() }()                                            // a glamour panic leaves outs[i] empty: rendered again in one piece
			opts := ansi.Options{WordWrap: width, ColorProfile: prof, Styles: *cfg} // as glamour.NewTermRenderer
			r := renderer.NewRenderer(renderer.WithNodeRenderers(
				util.Prioritized(ansi.NewRenderer(opts), 1000),
				util.Prioritized(spacerRenderer{}, 1000),
			))
			var b bytes.Buffer
			if r.Render(&b, src, doc) == nil {
				outs[i] = b.String()
			}
		}()
	}
	wg.Wait()

	var b strings.Builder
	b.WriteString(frame.BlockPrefix)
	for _, o := range outs {
		body, cut := strings.CutPrefix(o, frame.BlockPrefix)
		body, cut2 := strings.CutSuffix(body, frame.BlockSuffix)
		if o == "" || !cut || !cut2 {
			return "", false
		}
		b.WriteString(body)
	}
	b.WriteString(frame.BlockSuffix)
	return b.String(), true
}

// newMarkdown is goldmark configured as glamour.NewTermRenderer configures it.
func newMarkdown() goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.DefinitionList),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
}

// splittable lists the top-level blocks a piece may start or end with. Their output doesn't depend on
// what follows them, and depends on what precedes them only through "is it the first block", which the
// spacer answers. Lists, tables, HTML and the rest never sit at a cut. Code blocks are placeholder
// paragraphs by now (liftCodeBlocks), so they count as paragraphs.
func splittable(k ast.NodeKind) bool {
	return k == ast.KindParagraph || k == ast.KindHeading || k == ast.KindBlockquote
}

func topBlocks(root ast.Node) []ast.Node {
	var blocks []ast.Node
	for c := root.FirstChild(); c != nil; c = c.NextSibling() {
		blocks = append(blocks, c)
	}
	return blocks
}

// canCut reports whether a piece may start at blocks[i].
func canCut(blocks []ast.Node, i int) bool {
	return i > 0 && i < len(blocks) && splittable(blocks[i-1].Kind()) && splittable(blocks[i].Kind())
}

// pickCuts chooses up to n-1 cut points that split the source into pieces of about equal length.
func pickCuts(blocks []ast.Node, size, n int) []int {
	var cuts []int
	for i := 1; i < len(blocks) && len(cuts) < n-1; i++ {
		if canCut(blocks, i) && offset(blocks[i]) >= (len(cuts)+1)*size/n {
			cuts = append(cuts, i)
		}
	}
	return cuts
}

// piecesAt moves the blocks into one document per piece, each piece starting at a cut. Every document
// after the first starts with a spacer.
func piecesAt(blocks []ast.Node, cuts []int) []*ast.Document {
	var docs []*ast.Document
	start := 0
	for _, end := range append(cuts, len(blocks)) {
		d := ast.NewDocument()
		if start > 0 {
			d.AppendChild(d, &spacer{})
		}
		for _, b := range blocks[start:end] {
			d.AppendChild(d, b) // moves it out of root
		}
		docs = append(docs, d)
		start = end
	}
	return docs
}

// spacer stands before the first block of every piece after the first, so that block renders as it does
// mid-document: glamour gives a heading or paragraph its leading gap only when it has a previous sibling.
// spacerRenderer renders it as nothing.
type spacer struct{ ast.BaseBlock }

var kindSpacer = ast.NewNodeKind("MarkSpacer")

func (*spacer) Kind() ast.NodeKind              { return kindSpacer }
func (s *spacer) Dump(source []byte, level int) { ast.DumpHelper(s, source, level, nil, nil) }
func (*spacer) IsRaw() bool                     { return false }

type spacerRenderer struct{}

func (spacerRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindSpacer, func(util.BufWriter, []byte, ast.Node, bool) (ast.WalkStatus, error) {
		return ast.WalkContinue, nil
	})
}

// renderPlain draws text the way Glamour draws a document of plain paragraphs: the style's margins, text
// colour and wrapping, with every line kept (PreserveNewLines). It builds the syntax tree itself, a
// paragraph per run of non-blank lines and a text node per line, so nothing in the text is read as
// markdown.
// shortcut: one piece, not split across cores like renderChunked; split it if large .txt files feel slow.
func renderPlain(src, style string, width int, prof termenv.Profile) (string, error) {
	cfg, ok := glamourstyles.DefaultStyles[style]
	if !ok {
		return "", fmt.Errorf("unknown markdown style %q", style)
	}
	src = strings.ReplaceAll(src, "&", "&amp;") // Glamour unescapes HTML entities in text; this undoes that
	doc := ast.NewDocument()
	var para *ast.Paragraph
	end := func() { // the last line of a paragraph has no break after it
		if para != nil {
			para.LastChild().(*ast.Text).SetSoftLineBreak(false)
			para = nil
		}
	}
	off := 0
	for _, line := range strings.SplitAfter(src, "\n") {
		start, stop := off, off+len(strings.TrimRight(line, "\n"))
		off += len(line)
		if strings.TrimSpace(line) == "" {
			end()
			continue
		}
		if para == nil {
			para = ast.NewParagraph()
			doc.AppendChild(doc, para)
		}
		t := ast.NewTextSegment(text.NewSegment(start, stop))
		t.SetSoftLineBreak(true)
		para.AppendChild(para, t)
	}
	end()
	r := renderer.NewRenderer(renderer.WithNodeRenderers(util.Prioritized(ansi.NewRenderer(ansi.Options{WordWrap: width, PreserveNewLines: true, ColorProfile: prof, Styles: *cfg}), 1000)))
	var b bytes.Buffer
	err := r.Render(&b, []byte(src), doc)
	return b.String(), err
}
