package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/yuin/goldmark/text"

	"mark/internal/theme"
)

// Run with: go test -run x -bench . -benchmem

// Benchmarks draw as for a colour terminal. Without one, lipgloss v1 drops every colour code from the
// compiled styles, which would make frames look cheaper than they are (lipgloss v2 always emits colour).
func init() { lipgloss.SetColorProfile(termenv.TrueColor) }

// Each benchmark is one thing a user waits for. Results and how to read them: docs/performance.md.

const (
	small    = "../testdata/guide/getting-started.md"    // 39 lines of prose
	diagrams = "../testdata/mermaid/process-and-flow.md" // 5 mermaid diagrams
	stress   = "../testdata/edge-cases/stress-long.md"   // 1065 lines, 12 diagrams, tables and code
)

// open returns a model showing file in a 140x40 terminal, the size the benchmarks draw at.
func open(b *testing.B, file string) *model {
	m := newModel("../testdata", discover("../testdata"), file, defaultSettings())
	send(m, tea.WindowSizeMsg{Width: 140, Height: 40})
	if m.doc == nil {
		b.Fatalf("%s: %s", file, m.msg)
	}
	return m
}

// BenchmarkStartup is `mark testdata` up to the first frame: find the files, build the model, open index.md, draw.
func BenchmarkStartup(b *testing.B) {
	for b.Loop() {
		drawings.Clear() // a cold start: no diagram drawn yet
		files := discover("../testdata")
		m := newModel("../testdata", files, filepath.Join("../testdata", files[0]), defaultSettings())
		send(m, tea.WindowSizeMsg{Width: 140, Height: 40})
		m.View()
	}
}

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
	}{{"small", small, false}, {"diagrams", diagrams, false}, {"stress", stress, false}, {"stress-warm", stress, true}, {"over-limit", bigFile(b), false}} {
		b.Run(bc.name, func(b *testing.B) {
			drawings.Clear()
			for b.Loop() {
				if !bc.warm {
					drawings.Clear()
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

// BenchmarkView draws one frame of the long file: plain, with a find active (many highlights per line),
// and with each kind of overlay open.
func BenchmarkView(b *testing.B) {
	b.Run("plain", func(b *testing.B) {
		m := open(b, stress)
		for b.Loop() {
			m.View()
		}
	})
	b.Run("find", func(b *testing.B) {
		m := open(b, stress)
		m.find.SetValue("e")
		m.search()
		for b.Loop() {
			m.View()
		}
	})
	for _, o := range []struct{ name, key string }{{"help", "?"}, {"links", "o"}, {"picker", "t"}} {
		b.Run(o.name, func(b *testing.B) { // an overlay open over the document
			m := open(b, stress)
			press(m, o.key)
			for b.Loop() {
				m.View()
			}
		})
	}
}

// BenchmarkScroll is one keypress in the document: handle j, then draw the frame.
func BenchmarkScroll(b *testing.B) {
	m := open(b, stress)
	m.focus = docPane
	j := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")}
	for b.Loop() {
		if m.top() >= len(m.doc.lines)-m.viewH() {
			m.scrollTo(0)
		}
		send(m, j)
		m.View()
	}
}

// BenchmarkFind is one typed character in the find box: search the long file for a common word.
func BenchmarkFind(b *testing.B) {
	m := open(b, stress)
	m.find.SetValue("the")
	for b.Loop() {
		m.search()
	}
}

// BenchmarkLint is pressing L on the long file.
func BenchmarkLint(b *testing.B) {
	for b.Loop() {
		if _, err := lint(stress); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkThemeStep is one step in the theme picker with the long file open, up to the next frame: new
// styles, panes redrawn. The document is rendered once, renderDelay after the last step (Open/stress).
func BenchmarkThemeStep(b *testing.B) {
	m := open(b, stress)
	b.Cleanup(func() { m.setTheme(theme.Builtin["monochrome"], "monochrome") }) // styles is global
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("t")})
	down := tea.KeyMsg{Type: tea.KeyDown}
	for b.Loop() {
		send(m, down)
		m.View()
	}
}

// BenchmarkResize is one resize event with the long file open, up to the next frame. Like a theme step,
// the document is rendered once, renderDelay after the last event.
func BenchmarkResize(b *testing.B) {
	m := open(b, stress)
	sizes := [2]tea.WindowSizeMsg{{Width: 120, Height: 40}, {Width: 140, Height: 40}}
	i := 0
	for b.Loop() {
		i ^= 1
		send(m, sizes[i])
		m.View()
	}
}

// BenchmarkNavigate is moving between renders already in the cache, up to the next frame: following a
// link and pressing backspace, and leaving the theme picker with esc after previewing a theme.
func BenchmarkNavigate(b *testing.B) {
	b.Run("back", func(b *testing.B) {
		m := open(b, stress)
		m.focus = docPane
		backspace := tea.KeyMsg{Type: tea.KeyBackspace}
		m.follow("../index.md")
		settle(m)
		send(m, backspace)
		for b.Loop() {
			m.follow("../index.md")
			m.Update(backspace)
			m.View()
		}
		if m.fg != nil || !strings.HasSuffix(m.doc.path, "stress-long.md") {
			b.Fatal("navigation was not served from the cache")
		}
	})
	b.Run("picker-esc", func(b *testing.B) {
		m := open(b, stress)
		t, down, esc := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("t")}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyEsc}
		for b.Loop() {
			m.Update(t)
			m.Update(down)
			m.Update(esc)
			m.Update(renderMsg{m.gen}) // the re-render esc asks for, if any
			settle(m)
			m.View()
		}
		if m.fg != nil || m.themeName != defaultSettings().themeName {
			b.Fatal("esc was not served from the cache")
		}
	})
}

// BenchmarkConfig loads the example config: every option and two custom themes.
func BenchmarkConfig(b *testing.B) {
	for b.Loop() {
		if _, w := loadConfig("config.example.yaml"); len(w) != 0 {
			b.Fatal(w)
		}
	}
}
