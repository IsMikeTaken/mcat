// Package doc turns a file into a rendered, immutable document: read and sanitised, code blocks, tables
// and diagrams lifted out and boxed, markdown rendered by Glamour (in parallel pieces when long), headings,
// links and code blocks indexed in rendered coordinates. It also lints markdown. Nothing here touches the
// UI: a render takes everything it depends on in Opts, so it can run in the background.
package doc

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unsafe"

	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	"github.com/IsMikeTaken/mcat/internal/theme"
)

// Pos is a place in the rendered document: a line number and a terminal cell column.
type Pos struct{ Line, Col int }

// Span is a run of cells on one rendered line, End exclusive.
type Span struct{ Line, Start, End int }

// Heading is a heading as the contents list, the heading jump and the history know it.
type Heading struct {
	Level int
	Title string
	Line  int // rendered line
	Src   int // source line, 1-based
}

// Link is a link where it was rendered, and where it points.
type Link struct {
	Span
	Target string
}

// Doc is a file rendered for one width, plus what the UI needs to search and click in it.
type Doc struct {
	Path     string
	Lines    []string // rendered, with ANSI styling
	Plain    []string // the same lines without styling
	lower    []string // plain, lower-cased once for find
	Headings []Heading
	src      []string // source lines, to find where a source line was rendered
	Empty    bool     // nothing but whitespace
	Limited  bool     // markdown over renderLimit, shown as plain text
	Links    []Link
	Blocks   []Block // fenced code, in document order
	Tables   []Block // tables, their Code the markdown they were written as

	Format string
	Gutter int   // columns at the left that stay put when the lines are panned
	Wide   int   // width of the widest line when some don't fit, else 0
	Head   int   // rows that stay on screen when scrolled: a table's header
	Stops  []int // where each table column starts, past the gutter

	at      []int      // the source line shown on each row, for go to line
	Records [][]string // a table's rows, the header first, for the record view
}

// RetainedBytes estimates the document memory accounted for by the cache.
func (d *Doc) RetainedBytes() int {
	total := int(unsafe.Sizeof(*d)) + len(d.Path)
	lists := [][]string{d.Lines, d.lower, d.src}
	if !d.Limited {
		lists = append(lists, d.Plain)
	}
	for _, lines := range lists {
		total += cap(lines) * int(unsafe.Sizeof(""))
		for _, line := range lines {
			total += len(line) + 1
		}
	}
	total += cap(d.Headings)*int(unsafe.Sizeof(Heading{})) +
		cap(d.Links)*int(unsafe.Sizeof(Link{})) + cap(d.Blocks)*int(unsafe.Sizeof(Block{}))
	for _, heading := range d.Headings {
		total += len(heading.Title)
	}
	for _, link := range d.Links {
		total += len(link.Target)
	}
	for _, block := range d.Blocks {
		total += len(block.Lang) + len(block.Code)
	}
	total += (cap(d.at)+cap(d.Stops))*int(unsafe.Sizeof(0)) + cap(d.Tables)*int(unsafe.Sizeof(Block{}))
	for _, table := range d.Tables {
		total += len(table.Code)
	}
	for _, record := range d.Records {
		for _, cell := range record {
			total += len(cell) + int(unsafe.Sizeof(""))
		}
	}
	return total
}

// Block is a fenced code block as rendered: its box's rows [from, to), the first one the label, its left
// column and width. code is the source as written, for copying.
type Block struct {
	From, To, Col, Width int
	Lang, Code           string
}

// Opts is everything a render depends on besides the file. It is a copy taken on the UI loop, so a
// render running in the background never reads the theme or the limit while the UI changes them.
type Opts struct {
	Width  int
	Full   bool  // render even over limit (R)
	Limit  int64 // renderLimit when the render was asked for
	Styles theme.Styles
	View
}

// View is the reader's choices for one file.
type View struct {
	As        string // read as this format instead of the one the name says
	Source    bool   // the file as written, with line numbers
	Numbers   bool   // line numbers on code and data
	NoHeader  bool   // a table's first row is data
	Delimiter rune   // a table's separator, 0 to find it
	Filter    string // show only the matching lines of code, data and logs
}

// RenderLimit is the size above which markdown is shown as plain text unless asked for (R). Rendering costs
// about 0.75 s per MB, all of it before the first frame; see docs/performance.md. A var so tests can lower it.
var RenderLimit int64 = 2 << 20

// sniffLen is how much of a file is checked for NUL bytes, the sign of a binary file (git checks the
// first 8 KB, http.DetectContentType 512 bytes). Only this much is read before a binary file is refused.
const sniffLen = 1024

var errBinary = errors.New("binary file, not text")

// maxFile is the largest file mcat reads. Shown as plain text, a file costs about 13 times its size in
// memory (docs/performance.md, Open/over-limit), so 16 MiB is about 200 MB; larger is a log, not a document.
const maxFile = 16 << 20

var errTooLarge = errors.New("too large to show (over 16 MiB)")

// readHead reads up to sniffLen bytes and refuses binary content.
func readHead(f io.Reader) ([]byte, error) {
	head := make([]byte, sniffLen)
	n, err := io.ReadFull(f, head)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		err = nil
	}
	if err == nil && bytes.IndexByte(head[:n], 0) >= 0 {
		err = errBinary
	}
	return head[:n], err
}

// CheckText reports whether path can be shown, reading only its first sniffLen bytes.
func CheckText(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := readHead(f); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return nil
}

// readText reads a whole text file, refusing a binary one after its first sniffLen bytes.
func readText(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head, err := readHead(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	rest, err := io.ReadAll(io.LimitReader(f, maxFile-int64(len(head))+1))
	if err == nil && len(head)+len(rest) > maxFile {
		err = fmt.Errorf("%s: %w", filepath.Base(path), errTooLarge)
	}
	return append(head, rest...), err
}

// IsMarkdown reports a markdown file by its extension.
func IsMarkdown(p string) bool {
	e := strings.ToLower(filepath.Ext(p))
	return e == ".md" || e == ".markdown" || e == ".mdx"
}

var (
	codeOnce  sync.Once
	codeExts  map[string]bool
	codeNames map[string]bool
	codeGlobs []string
)

func initCodeIndex() {
	codeExts = make(map[string]bool)
	codeNames = make(map[string]bool)
	for _, l := range lexers.GlobalLexerRegistry.Lexers {
		cfg := l.Config()
		for _, pats := range [][]string{cfg.Filenames, cfg.AliasFilenames} {
			for _, pat := range pats {
				switch {
				case strings.HasPrefix(pat, "*.") && !strings.ContainsAny(pat[2:], "*?["):
					codeExts[strings.ToLower(pat[1:])] = true
				case !strings.ContainsAny(pat, "*?["):
					codeNames[pat] = true
				default:
					codeGlobs = append(codeGlobs, pat)
				}
			}
		}
	}
}

func isCodeFile(base string) bool {
	codeOnce.Do(initCodeIndex)
	if codeExts[strings.ToLower(filepath.Ext(base))] || codeNames[base] {
		return true
	}
	for _, pat := range codeGlobs {
		if ok, _ := filepath.Match(pat, base); ok {
			return true
		}
	}
	return false
}

func finalizePlain(lines []string) []string {
	plain := make([]string, len(lines))
	for i, line := range lines {
		// glamour v2 pads inline code with no-break spaces so it wraps as a unit; in the plain text they are
		// spaces, one cell wide either way, so find and copy see what the reader sees
		plain[i] = strings.ReplaceAll(ansi.Strip(line), "\u00a0", " ")
	}
	return plain
}

// sanitise keeps file content from sending escape sequences to the terminal, and expands tabs. It never
// adds or removes a line break (rawCode relies on that).
var sanitise = strings.NewReplacer("\x1b", "␛", "\r", "", "\t", "    ")

// clean is sanitise, with every other control code (C0, DEL and C1) blanked as well.
func clean(s string) string {
	s = sanitise.Replace(s)
	for i := range len(s) { // one pass: most files have nothing more to blank
		if c := s[i]; c < 0x20 && c != '\n' || c == 0x7f || c == 0xc2 && i+1 < len(s) && s[i+1] < 0xa0 {
			return strings.Map(func(r rune) rune {
				if r != '\n' && unicode.IsControl(r) {
					return '�'
				}
				return r
			}, s)
		}
	}
	return s
}

var charRef = regexp.MustCompile(`&#(?:[xX][0-9a-fA-F]+|[0-9]+);?`)

// defang replaces the character references Glamour would decode into control codes.
func defang(s string) string {
	if !strings.Contains(s, "&#") {
		return s
	}
	return charRef.ReplaceAllStringFunc(s, func(ref string) string {
		for _, r := range html.UnescapeString(ref) {
			if unicode.IsControl(r) && r != '\n' && r != '\t' {
				return "�"
			}
		}
		return ref
	})
}

// Load reads and renders a file. Text over o.limit is shown as plain text unless o.full is set.
// It is safe to run off the UI loop. Once ctx is cancelled it stops at the next stage and returns ctx.Err();
// glamour itself can't be interrupted, so that stage runs to its end.
func Load(ctx context.Context, path string, o Opts) (*Doc, error) {
	format := cmp.Or(o.As, FormatOf(path))
	d := &Doc{Path: path, Format: cmp.Or(format, FormatText)}
	switch {
	case format == FormatImage:
		return d, d.loadImage(o)
	case format == FormatPDF || format == FormatBinary || (o.Source && !IsText(d.Format)):
		return d, d.loadDetails(o)
	case !IsText(d.Format):
		md, err := bookMarkdown(path, format)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		md = clean(md)
		return d, d.loadMarkdown(ctx, md, []byte(md), o)
	}
	b, err := readText(path)
	if errors.Is(err, errBinary) && format == "" { // a file nobody knows: say what it is
		d.Format = FormatBinary
		return d, d.loadDetails(o)
	}
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return d, d.loadText(ctx, b, o)
}

// loadText renders a text file, b as it was written.
func (d *Doc) loadText(ctx context.Context, b []byte, o Opts) error {
	raw := strings.TrimPrefix(string(b), "\ufeff")
	src := clean(raw) // never let file content send escape sequences to the terminal
	d.Empty = strings.TrimSpace(src) == ""
	if d.Limited = !o.Full && int64(len(b)) > o.Limit; d.Limited { // too big to render: shown as-is, only wrapped
		d.Lines = strings.Split(ansi.Hardwrap(strings.TrimRight(src, "\n"), o.Width, true), "\n")
		d.Plain = d.Lines
		d.src = strings.Split(src, "\n") // so a lint finding can still be found in the page
		d.lower = lowerAll(d.Plain)
		return nil
	}
	if o.Source {
		return d.loadLines(ctx, src, b, o)
	}
	switch d.Format {
	case FormatMarkdown:
		if strings.EqualFold(filepath.Ext(d.Path), ".mdx") {
			src = showTags(src)
		}
		return d.loadMarkdown(ctx, src, b, o)
	case FormatHTML, FormatASCIIDoc, FormatRST:
		md, err := markupMarkdown(src, d.Format)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(d.Path), err)
		}
		md = clean(md)
		return d.loadMarkdown(ctx, md, []byte(md), o)
	case FormatCSV, FormatTSV:
		return d.loadTable(raw, o)
	case FormatText:
		d.src = strings.Split(src, "\n")
		out, err := renderPlain(src, o.Styles.Markdown, o.Width) // nothing in it is read as markdown
		if err != nil {
			return err
		}
		d.Lines = strings.Split(strings.Trim(out, "\n"), "\n")
		d.finish()
		return nil
	}
	return d.loadLines(ctx, src, b, o)
}

// finish derives what search and copy read from the rendered lines.
func (d *Doc) finish() {
	d.Plain = finalizePlain(d.Lines)
	d.lower = lowerAll(d.Plain)
}

// loadMarkdown renders markdown: src is it sanitised, b as it was written.
func (d *Doc) loadMarkdown(ctx context.Context, src string, b []byte, o Opts) error {
	width := o.Width
	src = defang(src)
	d.Empty = strings.TrimSpace(src) == ""
	root := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader([]byte(src)))
	md, blocks, tag := liftCodeBlocks(root, []byte(src))
	var boxes []drawn
	drew := make(chan struct{})
	go func() { // code boxes don't depend on glamour's output, so they are drawn while it runs
		defer close(drew)
		boxes = drawAll(ctx, blocks, o.Styles.Syntax)
	}()
	out, err := renderMarkdown(md, o.Styles.Markdown, width)
	<-drew
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	lines, at := dropBoxes(strings.Split(strings.Trim(out, "\n"), "\n"), boxes, tag, width, &o.Styles)
	d.Lines = lines
	raw, starts := strings.Split(string(b), "\n"), lineStarts(src)
	for i, c := range blocks {
		if at[i][1] == 0 { // a placeholder glamour didn't keep
			continue
		}
		if c.table != nil {
			d.Tables = append(d.Tables, Block{at[i][0], at[i][1], at[i][2], at[i][3], "table", c.code})
			continue
		}
		lang := c.lang
		if lang == "" {
			lang = "code"
		}
		d.Blocks = append(d.Blocks, Block{at[i][0], at[i][1], at[i][2], at[i][3], lang, rawCode(raw, src, starts, c)})
	}
	d.Plain = finalizePlain(d.Lines)
	d.index(root, []byte(src))
	if o.Styles.Generated {
		d.typeset(width, &o.Styles)
	}
	d.lower = lowerAll(d.Plain)
	d.src = strings.Split(src, "\n")
	return nil
}

// lineStarts is the byte offset of each line in s.
func lineStarts(s string) []int {
	starts := []int{0}
	for i := range len(s) {
		if s[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// rawCode is c's code as written in the file, tabs included. loadDoc expands tabs before parsing but keeps
// every line break, so a line of src is the same line of raw; a line that doesn't match up keeps src's text.
func rawCode(raw []string, src string, starts []int, c codeBlock) string {
	var b strings.Builder
	for i := range c.segs.Len() {
		seg := c.segs.At(i)
		val := src[seg.Start:seg.Stop]
		if seg.Padding > 0 { // part of an expanded tab: goldmark adds the spaces back
			val = strings.Repeat(" ", seg.Padding) + val
		}
		line, ok := slices.BinarySearch(starts, seg.Start)
		if !ok {
			line--
		}
		body, nl := strings.CutSuffix(val, "\n")
		if p := rawCut(raw[line], seg.Start-starts[line]); seg.Padding == 0 && p >= 0 {
			if r := strings.ReplaceAll(raw[line][p:], "\r", ""); clean(r) == body {
				val = r
				if nl {
					val += "\n"
				}
			}
		}
		b.WriteString(val)
	}
	return b.String()
}

// rawCut is the byte of raw where byte k of its sanitised line starts, or -1 inside an expanded tab.
func rawCut(raw string, k int) int {
	n := 0
	for i := 0; i < len(raw); i++ {
		if n == k {
			return i
		}
		if n > k {
			return -1
		}
		switch c := raw[i]; { // as clean
		case c == '\t':
			n += 4
		case c == '\r':
		case c == '\x1b':
			n += len("␛")
		case c < 0x20 && c != '\n' || c == 0x7f:
			n += len("�")
		case c == 0xc2 && i+1 < len(raw) && raw[i+1] < 0xa0:
			n += len("�")
			i++
		default:
			n++
		}
	}
	if n == k {
		return len(raw)
	}
	return -1
}

// typeset finishes what glamour's style can't express, in place so line numbers stay put: a rule under
// each top-level heading, on the blank line glamour leaves after it, and thematic breaks centred.
func (d *Doc) typeset(width int, st *theme.Styles) {
	for _, h := range d.Headings {
		if h.Level != 1 || h.Line+1 >= len(d.Plain) || strings.TrimSpace(d.Plain[h.Line+1]) != "" ||
			norm(d.Plain[h.Line]) != h.Title { // not found where it was looked for
			continue
		}
		text := strings.TrimLeft(d.Plain[h.Line], " ")
		indent := strings.Repeat(" ", len(d.Plain[h.Line])-len(text))
		rule := strings.Repeat("━", ansi.StringWidth(strings.TrimRight(text, " ")))
		d.Lines[h.Line+1], d.Plain[h.Line+1] = indent+st.Doc.H1Rule.Wrap(rule), indent+rule
	}
	block := 0
	for i, p := range d.Plain {
		for block < len(d.Blocks) && i >= d.Blocks[block].To {
			block++
		}
		if block < len(d.Blocks) && i >= d.Blocks[block].From {
			continue
		}
		if quoted, ok := strings.CutPrefix(strings.TrimSpace(p), "▎"); ok {
			marker, _, _ := strings.Cut(strings.TrimSpace(quoted), " ")
			var tone theme.SGR
			switch marker {
			case "[!NOTE]", "[!IMPORTANT]":
				tone = st.Status.Mode
			case "[!TIP]":
				tone = st.Success
			case "[!WARNING]":
				tone = st.Warning
			case "[!CAUTION]":
				tone = st.Error
			}
			if tone.On != "" {
				before, _, _ := strings.Cut(p, marker)
				start := ansi.StringWidth(before)
				end := start + len(marker)
				line := d.Lines[i]
				d.Lines[i] = ansi.Cut(line, 0, start) + tone.Wrap(marker) + ansi.Cut(line, end, ansi.StringWidth(p))
			}
		}
		if strings.TrimSpace(p) == theme.ThematicBreak {
			indent := strings.Repeat(" ", max((width-ansi.StringWidth(theme.ThematicBreak))/2, 0))
			d.Lines[i], d.Plain[i] = indent+st.Faint.Wrap(theme.ThematicBreak), indent+theme.ThematicBreak
		}
	}
}

func lowerAll(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.ToLower(l)
	}
	return out
}

func norm(s string) string { return strings.Join(strings.Fields(s), " ") }

// nodeText is the text inside n, without its marks.
func nodeText(n ast.Node, src []byte) string {
	var b strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Text:
			b.Write(c.Value(src))
			if c.SoftLineBreak() {
				b.WriteByte('\n')
			}
		case *ast.String:
			b.Write(c.Value)
		case *ast.AutoLink:
			b.Write(c.Label(src))
		case *ast.RawHTML:
			b.Write(c.Segments.Value(src))
		default:
			b.WriteString(nodeText(c, src))
		}
	}
	return b.String()
}

// index finds where each heading and link from the markdown source ended up in the rendered lines.
func (d *Doc) index(root ast.Node, src []byte) {
	hLine, lLine, lCol := 0, 0, 0 // search in document order so repeated words resolve to the right place
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			title := norm(nodeText(n, src))
			h := Heading{n.Level, title, max(hLine-1, 0), bytes.Count(src[:offset(n)], []byte("\n")) + 1}
			for i := hLine; i < len(d.Plain); i++ {
				part := norm(strings.TrimLeft(d.Plain[i], " #"))
				end := i + 1
				for part != "" && strings.HasPrefix(title, part+" ") && end < len(d.Plain) {
					next := norm(d.Plain[end])
					if next == "" {
						break
					}
					part += " " + next
					end++
				}
				if part == title {
					h.Line, hLine = i, end
					break
				}
			}
			d.Headings = append(d.Headings, h)
		case *ast.Link:
			d.addLink(norm(nodeText(n, src)), string(n.Destination), &lLine, &lCol)
		case *ast.AutoLink:
			u := string(n.URL(src))
			target := u
			if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(u, "mailto:") {
				target = "mailto:" + u
			}
			d.addLink(u, target, &lLine, &lCol)
		}
		return ast.WalkContinue, nil
	})
}

// addLink finds the link's text at or after line/col; glamour prints the URL right after it, so that is clickable too.
// Text wrapped over two lines is clickable on its first part.
func (d *Doc) addLink(label, target string, line, col *int) {
	if label == "" {
		return
	}
	for i := *line; i < len(d.Plain); i++ {
		p, from := d.Plain[i], 0
		if i == *line {
			from = *col
		}
		j := strings.Index(p[from:], label)
		if j < 0 {
			if head := d.wrappedHead(i, label); head != "" && strings.LastIndex(p, head) >= from {
				b := strings.LastIndex(p, head)
				d.Links = append(d.Links, Link{Span{i, ansi.StringWidth(p[:b]), ansi.StringWidth(p[:b+len(head)])}, target})
				*line, *col = i+1, 0
				return
			}
			continue
		}
		b, e := from+j, from+j+len(label)
		if rest := p[e:]; label != target && strings.HasPrefix(rest, " ") {
			if f := strings.Fields(rest); len(f) > 0 && strings.Contains(f[0], strings.TrimLeft(target, "./")) {
				e += strings.Index(rest, f[0]) + len(f[0])
			}
		}
		d.Links = append(d.Links, Link{Span{i, ansi.StringWidth(p[:b]), ansi.StringWidth(p[:e])}, target})
		*line, *col = i, e
		return
	}
}

// wrappedHead returns the start of label if line i ends with it and the next line starts with the rest.
func (d *Doc) wrappedHead(i int, label string) string {
	if i+1 >= len(d.Plain) {
		return ""
	}
	end, next := strings.TrimRight(d.Plain[i], " "), strings.TrimLeft(d.Plain[i+1], " ")
	words := strings.Fields(label)
	for k := len(words) - 1; k >= 1; k-- {
		head := strings.Join(words[:k], " ")
		if strings.HasSuffix(end, head) && strings.HasPrefix(next, strings.Join(words[k:], " ")) {
			return head
		}
	}
	return ""
}

var nonWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// words reduces text to its first few words, ignoring markup, so source and rendered lines compare.
func words(s string, n int) string {
	f := strings.Fields(nonWord.ReplaceAllString(s, " "))
	return strings.Join(f[:min(n, len(f))], " ")
}

// RenderedLine finds where source line n (1-based) was rendered: the first line after the nearest heading
// above it that holds the same opening words, or that heading itself.
func (d *Doc) RenderedLine(n int) int {
	if d.at != nil { // lines shown as written: the first row at or past it
		row, _ := slices.BinarySearch(d.at, n)
		return min(row, len(d.Lines)-1)
	}
	from := 0
	for _, h := range d.Headings {
		if h.Src <= n {
			from = h.Line
		}
	}
	if n < 1 || n > len(d.src) {
		return from
	}
	if needle := words(d.src[n-1], 3); needle != "" {
		for i := from; i < len(d.Plain); i++ {
			if strings.Contains(words(d.Plain[i], 1000), needle) {
				return i
			}
		}
	}
	return from
}

// LinkAt is the link at p, or nil.
func (d *Doc) LinkAt(p Pos) *Link {
	for i, l := range d.Links {
		if l.Line == p.Line && p.Col >= l.Start && p.Col < l.End {
			return &d.Links[i]
		}
	}
	return nil
}

// findCode matches code blocks by language, then by code: pattern is a case-insensitive regular expression,
// searched as plain text when it isn't one; empty matches every block. Each match is a block's label row.
func (d *Doc) findCode(ctx context.Context, pattern string) []Span {
	re, err := regexp.Compile("(?i)" + pattern)
	if err != nil {
		re = regexp.MustCompile("(?i)" + regexp.QuoteMeta(pattern))
	}
	var out []Span
	for _, b := range d.Blocks {
		if ctx.Err() != nil {
			return nil
		}
		if re.MatchString(b.Lang) || re.MatchString(b.Code) {
			out = append(out, Span{b.From, b.Col, b.Col + b.Width})
		}
	}
	return out
}

// Text returns the plain text between two positions (inclusive), in either order.
func (d *Doc) Text(a, b Pos) string {
	if b.Line < a.Line || (b.Line == a.Line && b.Col < a.Col) {
		a, b = b, a
	}
	var out []string
	for i := max(a.Line, 0); i <= min(b.Line, len(d.Plain)-1); i++ {
		from, to := 0, ansi.StringWidth(d.Plain[i])
		if i == a.Line {
			from = a.Col
		}
		if i == b.Line {
			to = b.Col + 1
		}
		from = max(from, d.Gutter) // line numbers and rails are not part of the text
		out = append(out, strings.TrimRight(ansi.Cut(d.Plain[i], from, to), " "))
	}
	return strings.Join(out, "\n")
}

// IsExternal reports a link that leaves the files: a URL or a mail address.
func IsExternal(target string) bool {
	return strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:")
}

// Resolve splits a link into a file (relative to the current one) and a heading anchor; either may be empty.
func Resolve(from, target string) (file, anchor string) {
	target, anchor, _ = strings.Cut(target, "#")
	if target == "" {
		return "", anchor
	}
	if u, err := url.PathUnescape(target); err == nil {
		target = u
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(from), target)
	}
	return target, anchor
}

// Anchors is each heading's anchor, in document order: a repeated one gets -1, -2, … as on GitHub.
func Anchors(titles []string) []string {
	out, used := make([]string, len(titles)), map[string]bool{}
	next := map[string]int{} // the last number tried per anchor, so many repeats stay linear
	for i, t := range titles {
		base := Slug(t)
		a := base
		for used[a] {
			next[base]++
			a = fmt.Sprintf("%s-%d", base, next[base])
		}
		out[i], used[a] = a, true
	}
	return out
}

// Slug turns a heading into its GitHub-style anchor.
func Slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}
