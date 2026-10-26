package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// issue is one lint finding at a 1-based source line.
type issue struct {
	line       int
	rule, text string
}

var (
	mdParser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()
	fenceRe  = regexp.MustCompile("^ {0,3}(```+|~~~+)")
)

// lint checks a markdown file. The rules follow markdownlint's (ids in comments) plus link checks that
// only a viewer that knows the files can do.
func lint(path string) ([]issue, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !isMarkdown(path) {
		return nil, fmt.Errorf("only markdown files can be linted")
	}
	var out []issue
	add := func(line int, rule, format string, a ...any) {
		out = append(out, issue{line, rule, fmt.Sprintf(format, a...)})
	}

	// line rules, outside code blocks
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	fence, fenceLine, blanks := "", 0, 0
	for i, l := range lines {
		n := i + 1
		if m := fenceRe.FindStringSubmatch(l); m != nil {
			blanks = 0
			switch {
			case fence == "":
				fence, fenceLine = m[1], n
			case strings.HasPrefix(m[1], fence[:1]) && len(m[1]) >= len(fence):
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
	seen, prev, h1s, first := map[string]int{}, 0, 0, true
	ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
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
			s := slug(norm(string(n.Text(b))))
			if l, dup := seen[s]; dup {
				add(lineOf(n), "duplicate-heading", "same anchor #%s as the heading on line %d; links reach only that one", s, l) // MD024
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
			checkLink(path, string(n.Destination), len(n.Text(b)) == 0, slugs, func(f string, a ...any) {
				add(lineOf(n), "link", f, a...)
			})
		}
		if n.Kind() != ast.KindDocument && n.Type() == ast.TypeBlock {
			first = false
		}
		return ast.WalkContinue, nil
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].line < out[j].line })
	return out, nil
}

// checkLink reports empty links (MD042) and local links whose file or heading doesn't exist.
func checkLink(from, dest string, noText bool, slugs map[string]bool, report func(string, ...any)) {
	switch {
	case dest == "":
		report("link has no target")
		return
	case noText:
		report("link %s has no text", dest)
	}
	if strings.Contains(dest, "://") || strings.HasPrefix(dest, "mailto:") {
		return // external: not checked, it would need the network
	}
	file, anchor := resolve(from, dest)
	if file != "" {
		info, err := os.Stat(file)
		if err != nil {
			report("%s does not exist", dest)
			return
		}
		if anchor == "" || info.IsDir() || !isMarkdown(file) {
			return
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return
		}
		slugs = headingSlugs(mdParser.Parse(text.NewReader(b)), b)
	}
	if anchor != "" && !slugs[strings.ToLower(anchor)] {
		in := file
		if in == "" {
			in = from
		}
		report("no heading for #%s in %s", anchor, filepath.Base(in))
	}
}

func headingSlugs(root ast.Node, src []byte) map[string]bool {
	slugs := map[string]bool{}
	ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			slugs[slug(norm(string(h.Text(src))))] = true
		}
		return ast.WalkContinue, nil
	})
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
