// Package doc turns a file into a rendered, immutable document: read and sanitised, code blocks and
// diagrams lifted out and boxed, markdown rendered by Glamour (in parallel pieces when long), headings
// and links indexed in rendered coordinates. It also lints markdown. Nothing here touches the UI: a
// render takes everything it depends on in Opts, so it can run in the background.
package doc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	"mark/internal/theme"
)

// Pos is a place in the rendered document: a line number and a terminal cell column.
type Pos struct{ Line, Col int }

// Span is a run of cells on one rendered line, End exclusive.
type Span struct{ Line, Start, End int }

// Heading is a heading as the contents list and the history know it.
type Heading struct {
	Level int
	Title string
	Line  int // rendered line
	src   int // source line, 1-based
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
}

// Opts is everything a render depends on besides the file. It is a copy taken on the UI loop, so a
// render running in the background never reads the theme or the limit while the UI changes them.
type Opts struct {
	Width   int
	Full    bool  // render even over limit (R)
	Limit   int64 // renderLimit when the render was asked for
	Styles  theme.Styles
	Profile termenv.Profile // colours the terminal shows
}

// RenderLimit is the size above which markdown is shown as plain text unless asked for (R). Rendering costs
// about 0.75 s per MB, all of it before the first frame; see docs/performance.md. A var so tests can lower it.
var RenderLimit int64 = 2 << 20

// sniffLen is how much of a file is checked for NUL bytes, the sign of a binary file (git checks the
// first 8 KB, http.DetectContentType 512 bytes). Only this much is read before a binary file is refused.
const sniffLen = 1024

var errBinary = errors.New("binary file, not text")

// maxFile is the largest file mark reads. Shown as plain text, a file costs about 13 times its size in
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

func isMarkdown(p string) bool {
	e := strings.ToLower(filepath.Ext(p))
	return e == ".md" || e == ".markdown"
}

// Supported reports whether the viewer shows p: markdown or plain text.
func Supported(p string) bool { return isMarkdown(p) || strings.EqualFold(filepath.Ext(p), ".txt") }

// Load reads and renders a file. Markdown over o.limit is shown as plain text unless o.full is set.
// It is safe to run off the UI loop. Once ctx is cancelled it stops at the next stage and returns ctx.Err();
// glamour itself can't be interrupted, so that stage runs to its end.
func Load(ctx context.Context, path string, o Opts) (*Doc, error) {
	width := o.Width
	b, err := readText(path)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// never let file content send escape sequences to the terminal
	src := strings.NewReplacer("\x1b", "␛", "\r", "", "\t", "    ").Replace(string(b))
	d := &Doc{Path: path, Empty: strings.TrimSpace(src) == ""}

	d.Limited = !o.Full && int64(len(b)) > o.Limit
	if d.Limited { // too big to render: shown as-is, only wrapped
		d.Lines = strings.Split(ansi.Hardwrap(strings.TrimRight(src, "\n"), width, true), "\n")
		d.Plain = d.Lines
		d.src = strings.Split(src, "\n") // so a lint finding can still be found in the page
		d.lower = lowerAll(d.Plain)
		return d, nil
	}

	if !isMarkdown(path) { // plain text: Glamour draws it as a document, but nothing in it is read as markdown
		out, err := renderPlain(src, o.Styles.Markdown, width, o.Profile)
		if err != nil {
			return nil, err
		}
		d.Lines = strings.Split(strings.Trim(out, "\n"), "\n")
		d.Plain = make([]string, len(d.Lines))
		for i, l := range d.Lines {
			d.Plain[i] = ansi.Strip(l)
		}
		d.src, d.lower = strings.Split(src, "\n"), lowerAll(d.Plain)
		return d, nil
	}
	root := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader([]byte(src)))
	md, blocks, tag := liftCodeBlocks(root, []byte(src))
	var boxes []drawn
	drew := make(chan struct{})
	go func() { // code boxes don't depend on glamour's output, so they are drawn while it runs
		defer close(drew)
		boxes = drawAll(ctx, blocks, o.Styles.Code, chromaFormat(o.Profile))
	}()
	out, err := renderMarkdown(md, o.Styles.Markdown, width, o.Profile)
	<-drew
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d.Lines = dropBoxes(strings.Split(strings.Trim(out, "\n"), "\n"), boxes, tag, width, &o.Styles)
	d.Plain = make([]string, len(d.Lines))
	for i, l := range d.Lines {
		d.Plain[i] = ansi.Strip(l)
	}
	d.lower = lowerAll(d.Plain)
	d.index(root, []byte(src))
	d.src = strings.Split(src, "\n")
	return d, nil
}

func lowerAll(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.ToLower(l)
	}
	return out
}

func norm(s string) string { return strings.Join(strings.Fields(s), " ") }

// index finds where each heading and link from the markdown source ended up in the rendered lines.
func (d *Doc) index(root ast.Node, src []byte) {
	hLine, lLine, lCol := 0, 0, 0 // search in document order so repeated words resolve to the right place
	ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			title := norm(string(n.Text(src)))
			h := Heading{n.Level, title, max(hLine-1, 0), bytes.Count(src[:offset(n)], []byte("\n")) + 1} // shortcut: a heading that wraps isn't matched and points at the previous one
			for i := hLine; i < len(d.Plain); i++ {
				if norm(strings.TrimLeft(d.Plain[i], " #")) == title {
					h.Line, hLine = i, i+1
					break
				}
			}
			d.Headings = append(d.Headings, h)
		case *ast.Link:
			d.addLink(norm(string(n.Text(src))), string(n.Destination), &lLine, &lCol)
		case *ast.AutoLink:
			u := string(n.URL(src))
			d.addLink(u, u, &lLine, &lCol)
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
	from := 0
	for _, h := range d.Headings {
		if h.src <= n {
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

// Find returns every case-insensitive match of q, in order.
func (d *Doc) Find(q string) []Span {
	q = strings.ToLower(q)
	var out []Span
	for i, lp := range d.lower {
		for off := 0; ; {
			j := strings.Index(lp[off:], q)
			if j < 0 {
				break
			}
			b := off + j
			out = append(out, Span{i, ansi.StringWidth(lp[:b]), ansi.StringWidth(lp[:b+len(q)])})
			off = b + len(q)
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
