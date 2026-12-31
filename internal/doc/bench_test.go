package doc

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"charm.land/glamour/v2"
	glamourstyles "charm.land/glamour/v2/styles"
	"github.com/yuin/goldmark/text"
)

// bigFile writes the stress file 25 times over (2.6 MB, over renderLimit) into a temp dir.
func bigFile(b *testing.B) string {
	src, err := os.ReadFile(stress)
	if err != nil {
		b.Fatal(err)
	}
	p := filepath.Join(b.TempDir(), "big.md")
	if err := os.WriteFile(p, []byte(strings.Repeat(string(src), 25)), 0o644); err != nil {
		b.Fatal(err)
	}
	return p
}

// BenchmarkOpen renders a file seen for the first time: following a link to it, or coming back from the
// editor. over-limit is a 2.6 MB file, shown as plain text. stress-warm is the same file rendered again
// after a theme step or resize: its diagrams come from the cache. In the app all of these run in the
// background; a file already in the render cache costs nothing (see BenchmarkNavigate).
func BenchmarkOpen(b *testing.B) {
	for _, bc := range []struct {
		name, file string
		warm       bool
	}{{"small", small, false}, {"diagrams", diagrams, false}, {"stress", stress, false}, {"stress-warm", stress, true}, {"over-limit", bigFile(b), false}, {"txt", "../../testdata/reference/notes.txt", false}} {
		b.Run(bc.name, func(b *testing.B) {
			Drawings.Clear()
			for b.Loop() {
				if !bc.warm {
					Drawings.Clear()
				}
				if _, err := loadAt(bc.file, 100, false); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkGlamour is the markdown stage of rendering the stress file on its own: one glamour render,
// and the same split into pieces rendered in parallel (render.go). The output is identical.
func BenchmarkGlamour(b *testing.B) {
	src, err := readText(stress)
	if err != nil {
		b.Fatal(err)
	}
	md, _, _ := liftCodeBlocks(mdParser.Parse(text.NewReader(src)), src)
	b.Run("single", func(b *testing.B) {
		for b.Loop() {
			r, _ := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"), glamour.WithWordWrap(100))
			r.Render(md)
		}
	})
	b.Run("split", func(b *testing.B) {
		for b.Loop() {
			if _, ok := renderChunked([]byte(md), glamourstyles.DefaultStyles["dark"], 100, min(chunkMax, runtime.GOMAXPROCS(0))); !ok {
				b.Fatal("not split")
			}
		}
	})
}

// BenchmarkLint is pressing L on the long file.
func BenchmarkLint(b *testing.B) {
	for b.Loop() {
		if _, err := Lint(b.Context(), stress); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkStages splits rendering the stress file into its stages, to show where Open/stress goes:
// parse, lift the code blocks and tables out, draw the boxes (diagrams cached, as on a re-render), drop
// them into glamour's output, index headings, links and code blocks. Glamour itself is BenchmarkGlamour.
// find is one search.
func BenchmarkStages(b *testing.B) {
	src, err := readText(stress)
	if err != nil {
		b.Fatal(err)
	}
	st := optsNow(100, false).Styles
	root := mdParser.Parse(text.NewReader(src))
	md, blocks, tag := liftCodeBlocks(root, src)
	boxes := drawAll(context.Background(), blocks, st.Syntax)
	out, err := renderMarkdown(md, st.Markdown, 100)
	if err != nil {
		b.Fatal(err)
	}
	lines := strings.Split(strings.Trim(out, "\n"), "\n")
	d, err := loadAt(stress, 100, false)
	if err != nil {
		b.Fatal(err)
	}
	for _, bc := range []struct {
		name string
		f    func()
	}{
		{"parse", func() { mdParser.Parse(text.NewReader(src)) }},
		{"lift", func() { liftCodeBlocks(root, src) }},
		{"draw", func() { drawAll(context.Background(), blocks, st.Syntax) }},
		{"drop", func() { dropBoxes(lines, boxes, tag, 100, &st) }},
		{"index", func() { (&Doc{Lines: d.Lines, Plain: d.Plain, src: d.src}).index(root, src) }},
		{"find", func() { d.Search(context.Background(), "the") }},
	} {
		b.Run(bc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				bc.f()
			}
		})
	}
}

// BenchmarkTables lays out every table in the stress file at the reading width.
func BenchmarkTables(b *testing.B) {
	src, err := readText(stress)
	if err != nil {
		b.Fatal(err)
	}
	_, blocks, _ := liftCodeBlocks(mdParser.Parse(text.NewReader(src)), src)
	st := optsNow(100, false).Styles
	var tables []*tableBlock
	for _, c := range blocks {
		if c.table != nil {
			tables = append(tables, c.table)
		}
	}
	if len(tables) == 0 {
		b.Fatal("the stress file has no tables")
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, t := range tables {
			t.render(96, &st)
		}
	}
}

// BenchmarkFindLarge measures scanning and indexing every match in a 3 MiB document.
func BenchmarkFindLarge(b *testing.B) {
	line := "The entries are ready for review. See the details below.\n"
	path := filepath.Join(b.TempDir(), "large.md")
	if err := os.WriteFile(path, []byte(strings.Repeat(line, (3<<20)/len(line))), 0600); err != nil {
		b.Fatal(err)
	}
	d, err := loadAt(path, 100, false)
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		if d.Search(ctx, "e").Count() == 0 {
			b.Fatal("no search hits")
		}
	}
}

func BenchmarkLintRepeatedTargets(b *testing.B) {
	dir := b.TempDir()
	index, guide := filepath.Join(dir, "index.md"), filepath.Join(dir, "guide.md")
	if err := os.WriteFile(index, []byte("# Contents\n\n"+strings.Repeat("- [Guide](guide.md#guide)\n", 100)), 0600); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(guide, []byte("# Guide\n\n"+strings.Repeat("Some ordinary prose written for the guide.\n\n", 2000)), 0600); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if issues, err := Lint(b.Context(), index); err != nil || len(issues) != 0 {
			b.Fatalf("lint: %v %v", issues, err)
		}
	}
}
