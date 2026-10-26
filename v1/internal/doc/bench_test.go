package doc

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/glamour"
	"github.com/muesli/termenv"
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
	}{{"small", small, false}, {"diagrams", diagrams, false}, {"stress", stress, false}, {"stress-warm", stress, true}, {"over-limit", bigFile(b), false}, {"txt", "../../../testdata/reference/notes.txt", false}} {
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
			if _, ok := renderChunked([]byte(md), "dark", 100, min(chunkMax, runtime.GOMAXPROCS(0)), termenv.TrueColor); !ok {
				b.Fatal("not split")
			}
		}
	})
}

// BenchmarkLint is pressing L on the long file.
func BenchmarkLint(b *testing.B) {
	for b.Loop() {
		if _, err := Lint(stress); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkStages splits rendering the stress file into its stages, to show where Open/stress goes:
// parse, lift the code blocks out, draw the boxes (diagrams cached, as on a re-render), drop them into
// glamour's output, index headings and links. Glamour itself is BenchmarkGlamour. find is one search.
func BenchmarkStages(b *testing.B) {
	src, err := readText(stress)
	if err != nil {
		b.Fatal(err)
	}
	st := optsNow(100, false).Styles
	root := mdParser.Parse(text.NewReader(src))
	md, blocks, tag := liftCodeBlocks(root, src)
	boxes := drawAll(context.Background(), blocks, st.Code, "terminal16m")
	out, err := renderMarkdown(md, st.Markdown, 100, termenv.TrueColor)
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
		{"draw", func() { drawAll(context.Background(), blocks, st.Code, "terminal16m") }},
		{"drop", func() { dropBoxes(lines, boxes, tag, 100, &st) }},
		{"index", func() { (&Doc{Lines: d.Lines, Plain: d.Plain}).index(root, src) }},
		{"find", func() { d.Find("the") }},
	} {
		b.Run(bc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				bc.f()
			}
		})
	}
}
