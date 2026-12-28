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
	var out []Issue
	add := func(line int, rule, format string, a ...any) {
		out = append(out, Issue{line, rule, fmt.Sprintf(format, a...)})
	}

	// line rules, outside code blocks
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	fence, fenceLine, blanks := "", 0, 0
	for i, l := range lines {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		l = strings.TrimSuffix(l, "\r") // Windows line endings
		n := i + 1
		if m := fenceRe.FindStringSubmatch(l); m != nil {
			blanks = 0
			switch {
			case fence == "":
				fence, fenceLine = m[1], n
			case strings.HasPrefix(m[1], fence[:1]) && len(m[1]) >= len(fence) &&
				strings.TrimSpace(l[len(m[0]):]) == "": // a closing fence has nothing after it
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		if t := strings.TrimRight(l, " \t"); t != l && l[len(t):] != "  " { // two spaces is a hard line break
			add(n, "trailing-space", "trailing whitespace") // MD009
		}
		if strings.Contains(l, "\t") {
			add(n, "hard-tab", "tab character; use spaces") // MD010
		}
		if strings.TrimSpace(l) == "" {
			if blanks++; blanks == 2 {
				add(n, "blank-lines", "more than one blank line in a row") // MD012
			}
		} else {
			blanks = 0
		}
	}
	if fence != "" {
		add(fenceLine, "unclosed-fence", "code block is never closed; the rest of the file is code")
	}

	// structure and link rules, from the parsed document
	starts := []int{0} // byte offset of each line, to turn offsets into line numbers
	for i, c := range b {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	lineOf := func(n ast.Node) int { return sort.SearchInts(starts, offset(n)+1) }
	root := mdParser.Parse(text.NewReader(b))
	slugs := headingSlugs(root, b)
	targets := make(map[string]lintTarget)
	seen, prev, h1s, first := map[string]int{}, 0, 0, true
	if err := ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if err := ctx.Err(); err != nil {
			return ast.WalkStop, err
		}
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			if first && n.Level != 1 {
				add(lineOf(n), "first-heading", "file should start with a top-level # heading") // MD041
			}
			if prev > 0 && n.Level > prev+1 {
				add(lineOf(n), "heading-increment", "heading jumps from level %d to %d", prev, n.Level) // MD001
			}
			if n.Level == 1 {
				if h1s++; h1s == 2 {
					add(lineOf(n), "single-h1", "more than one top-level # heading") // MD025
				}
			}
			s := Slug(norm(string(n.Text(b))))
			if l, dup := seen[s]; dup {
				add(lineOf(n), "duplicate-heading", "same anchor #%s as the heading on line %d; a link to it reaches only the first", s, l) // MD024
			} else {
				seen[s] = lineOf(n)
			}
			prev = n.Level
		case *ast.FencedCodeBlock:
			if n.Info == nil {
				add(lineOf(n), "fence-language", "code block has no language") // MD040
			}
		case *ast.Image:
			if len(n.Text(b)) == 0 {
				add(lineOf(n), "image-alt", "image has no alt text") // MD045
			}
		case *ast.Link:
			checkLink(path, string(n.Destination), len(n.Text(b)) == 0, slugs, targets, func(f string, a ...any) {
				add(lineOf(n), "link", f, a...)
			})
		}
		if n.Kind() != ast.KindDocument && n.Type() == ast.TypeBlock {
			first = false
		}
		return ast.WalkContinue, nil
	}); err != nil {
		return nil, err
	}
	slices.SortStableFunc(out, func(a, b Issue) int { return cmp.Compare(a.Line, b.Line) })
	return out, nil
}

// checkLink reports empty links (MD042) and local links whose file or heading doesn't exist.
func checkLink(from, dest string, noText bool, slugs map[string]bool, targets map[string]lintTarget, report func(string, ...any)) {
	switch {
	case dest == "":
		report("link has no target")
		return
	case noText:
		report("link %s has no text", dest)
	}
	if IsExternal(dest) {
		return // external: not checked, it would need the network
	}
	file, anchor := Resolve(from, dest)
	if file != "" {
		if anchor == "" || !IsMarkdown(file) {
			if _, err := os.Stat(file); err != nil {
				report("%s does not exist", dest)
			}
			return
		}
		target, ok := targets[file]
		if !ok {
			target = lintAnchorTarget(file)
			targets[file] = target
		}
		if target.err != nil {
			if errors.Is(target.err, os.ErrNotExist) {
				report("%s does not exist", dest)
			} else {
				report("can't check %s: %v", dest, target.err)
			}
			return
		}
		if target.slugs == nil { // directory
			return
		}
		slugs = target.slugs
	}
	if anchor != "" && !slugs[strings.ToLower(anchor)] {
		in := file
		if in == "" {
			in = from
		}
		report("no heading for #%s in %s", anchor, filepath.Base(in))
	}
}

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
	ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			titles = append(titles, norm(string(h.Text(src))))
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
