package doc

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// Issue is one lint finding at a 1-based source line.
type Issue struct {
	Line       int
	Rule, Text string
}

var (
	mdParser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()
	fenceRe  = regexp.MustCompile("^ {0,3}(```+|~~~+)")
)

// Lint checks a markdown file. The rules follow markdownlint's (ids in comments) plus link checks that
// only a viewer that knows the files can do.
func Lint(path string) ([]Issue, error) {
	return LintContext(context.Background(), path)
}

// LintContext stops work when the viewer switches away from the source.
func LintContext(ctx context.Context, path string) ([]Issue, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !IsMarkdown(path) {
		return nil, errors.New("only markdown files can be linted")
	}
	b, err := readLintText(path)
	if err != nil {
		return nil, err
	}
	l := linter{path: path, src: b, starts: []int{0}, targets: map[string]lintTarget{}, headings: map[string]int{}}
	for i, c := range b {
		if c == '\n' {
			l.starts = append(l.starts, i+1)
		}
	}
	if err := l.lines(ctx); err != nil {
		return nil, err
	}
	if err := l.structure(ctx); err != nil {
		return nil, err
	}
	slices.SortStableFunc(l.issues, func(a, b Issue) int { return cmp.Compare(a.Line, b.Line) })
	return l.issues, nil
}

// linter checks one file.
type linter struct {
	path   string
	src    []byte
	starts []int // byte offset of each line, to turn offsets into line numbers
	issues []Issue

	slugs    map[string]bool       // the file's own anchors
	targets  map[string]lintTarget // the anchors of the files it links to
	headings map[string]int        // the line of the first heading with each anchor
	level    int                   // of the heading before, 0 at the start
	titles   int                   // how many level 1 headings there were
}

func (l *linter) add(line int, rule, format string, a ...any) {
	l.issues = append(l.issues, Issue{line, rule, fmt.Sprintf(format, a...)})
}

func (l *linter) lineOf(n ast.Node) int { return sort.SearchInts(l.starts, offset(n)+1) }

// lines checks the rules about single lines, which hold outside code blocks.
func (l *linter) lines(ctx context.Context) error {
	fence, fenceLine, blanks := "", 0, 0
	n := 0
	for line := range strings.SplitSeq(strings.TrimSuffix(string(l.src), "\n"), "\n") {
		if err := ctx.Err(); err != nil {
			return err
		}
		n++
		line = strings.TrimSuffix(line, "\r") // Windows line endings
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			blanks = 0
			if fence == "" {
				fence, fenceLine = m[1], n
			} else if closesFence(fence, m[1], line[len(m[0]):]) {
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		l.spaces(n, line)
		if strings.TrimSpace(line) != "" {
			blanks = 0
		} else if blanks++; blanks == 2 {
			l.add(n, "blank-lines", "more than one blank line in a row") // MD012
		}
	}
	if fence != "" {
		l.add(fenceLine, "unclosed-fence", "code block is never closed; the rest of the file is code")
	}
	return nil
}

// closesFence reports whether a fence line ends the block that fence opened: the same character, at least
// as many of them, and nothing after it.
func closesFence(fence, marks, rest string) bool {
	return marks[0] == fence[0] && len(marks) >= len(fence) && strings.TrimSpace(rest) == ""
}

func (l *linter) spaces(n int, line string) {
	if t := strings.TrimRight(line, " \t"); t != line && line[len(t):] != "  " { // two spaces is a hard line break
		l.add(n, "trailing-space", "trailing whitespace") // MD009
	}
	if strings.Contains(line, "\t") {
		l.add(n, "hard-tab", "tab character; use spaces") // MD010
	}
}

// structure checks the headings, code blocks, images and links of the parsed document.
func (l *linter) structure(ctx context.Context) error {
	root := mdParser.Parse(text.NewReader(l.src))
	l.slugs = headingSlugs(root, l.src)
	first := true // no block seen yet
	return ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if err := ctx.Err(); err != nil {
			return ast.WalkStop, err
		}
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			if first && n.Level != 1 {
				l.add(l.lineOf(n), "first-heading", "file should start with a top-level # heading") // MD041
			}
			l.heading(n)
		case *ast.FencedCodeBlock:
			if n.Info == nil {
				l.add(l.lineOf(n), "fence-language", "code block has no language") // MD040
			}
		case *ast.Image:
			if nodeText(n, l.src) == "" {
				l.add(l.lineOf(n), "image-alt", "image has no alt text") // MD045
			}
		case *ast.Link:
			l.link(n)
		}
		if n.Kind() != ast.KindDocument && n.Type() == ast.TypeBlock {
			first = false
		}
		return ast.WalkContinue, nil
	})
}

func (l *linter) heading(n *ast.Heading) {
	line := l.lineOf(n)
	if l.level > 0 && n.Level > l.level+1 {
		l.add(line, "heading-increment", "heading jumps from level %d to %d", l.level, n.Level) // MD001
	}
	l.level = n.Level
	if n.Level == 1 {
		if l.titles++; l.titles == 2 {
			l.add(line, "single-h1", "more than one top-level # heading") // MD025
		}
	}
	slug := Slug(norm(nodeText(n, l.src)))
	if other, dup := l.headings[slug]; dup {
		l.add(line, "duplicate-heading", "same anchor #%s as the heading on line %d; a link to it reaches only the first", slug, other) // MD024
	} else {
		l.headings[slug] = line
	}
}

// link reports empty links (MD042) and local links whose file or heading doesn't exist.
func (l *linter) link(n *ast.Link) {
	line, dest := l.lineOf(n), string(n.Destination)
	if dest == "" {
		l.add(line, "link", "link has no target")
		return
	}
	if nodeText(n, l.src) == "" {
		l.add(line, "link", "link %s has no text", dest)
	}
	if IsExternal(dest) {
		return // not checked, it would need the network
	}
	file, anchor := Resolve(l.path, dest)
	slugs := l.slugs
	if file != "" {
		target := l.target(file, anchor != "")
		switch {
		case errors.Is(target.err, os.ErrNotExist):
			l.add(line, "link", "%s does not exist", dest)
		case target.err != nil:
			l.add(line, "link", "can't check %s: %v", dest, target.err)
		}
		if target.slugs == nil { // nothing with headings to look in
			return
		}
		slugs = target.slugs
	}
	if anchor != "" && !slugs[strings.ToLower(anchor)] {
		l.add(line, "link", "no heading for #%s in %s", anchor, filepath.Base(cmp.Or(file, l.path)))
	}
}

// target is what a link to file finds. Its headings are only read when the link has an anchor.
func (l *linter) target(file string, anchor bool) lintTarget {
	if !anchor || !IsMarkdown(file) {
		_, err := os.Stat(file)
		return lintTarget{err: err}
	}
	target, ok := l.targets[file]
	if !ok {
		target = lintAnchorTarget(file)
		l.targets[file] = target
	}
	return target
}

// lintTarget is a file that a link goes to: its anchors (nil for a folder or a file without headings), or
// why it can't be read.
type lintTarget struct {
	slugs map[string]bool
	err   error
}

func lintAnchorTarget(path string) lintTarget {
	info, err := os.Stat(path)
	if err != nil {
		return lintTarget{err: err}
	}
	if info.IsDir() {
		return lintTarget{}
	}
	b, err := readRegularLintText(path, info)
	if err != nil {
		return lintTarget{err: err}
	}
	return lintTarget{slugs: headingSlugs(mdParser.Parse(text.NewReader(b)), b)}
}

func readLintText(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	return readRegularLintText(path, info)
}

func readRegularLintText(path string, info os.FileInfo) ([]byte, error) {
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", filepath.Base(path))
	}
	if info.Size() > maxFile {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), errTooLarge)
	}
	return readText(path)
}

func headingSlugs(root ast.Node, src []byte) map[string]bool {
	var titles []string
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			titles = append(titles, norm(nodeText(h, src)))
		}
		return ast.WalkContinue, nil
	})
	slugs := map[string]bool{}
	for _, a := range Anchors(titles) {
		slugs[a] = true
	}
	return slugs
}

// offset is where a node starts in the source: an inline node's first text (or, with no text, the end of
// the text before it), a fenced block's opening fence, or a block's first line.
func offset(n ast.Node) int {
	for t := n; t != nil; t = t.FirstChild() {
		if tx, ok := t.(*ast.Text); ok {
			return tx.Segment.Start
		}
	}
	for p := n.PreviousSibling(); p != nil && n.Type() == ast.TypeInline; p = p.PreviousSibling() {
		if tx, ok := p.(*ast.Text); ok {
			return tx.Segment.Stop - 1
		}
	}
	for c := n; c != nil; c = c.Parent() {
		if f, ok := c.(*ast.FencedCodeBlock); ok {
			if f.Info != nil {
				return f.Info.Segment.Start
			}
			if f.Lines().Len() > 0 {
				return f.Lines().At(0).Start - 1 // the newline ending the opening fence
			}
		}
		if c.Type() == ast.TypeBlock && c.Lines().Len() > 0 {
			return c.Lines().At(0).Start
		}
	}
	return 0
}
