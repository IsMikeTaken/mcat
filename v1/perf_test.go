package main

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"mark/internal/config"
	"mark/internal/doc"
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
	m := newModel("../testdata", discover("../testdata"), file, config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 140, Height: 40})
	if m.doc == nil {
		b.Fatalf("%s: %s", file, m.msg)
	}
	return m
}

// BenchmarkStartup is `mark testdata` up to the first frame: find the files, build the model, open index.md, draw.
func BenchmarkStartup(b *testing.B) {
	for b.Loop() {
		doc.Drawings.Clear() // a cold start: no diagram drawn yet
		files := discover("../testdata")
		m := newModel("../testdata", files, filepath.Join("../testdata", files[0]), config.Defaults())
		send(m, tea.WindowSizeMsg{Width: 140, Height: 40})
		m.View()
	}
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
		if m.top() >= len(m.doc.Lines)-m.viewH() {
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
		if m.fg != nil || !strings.HasSuffix(m.doc.Path, "stress-long.md") {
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
		if m.fg != nil || m.themeName != config.Defaults().ThemeName {
			b.Fatal("esc was not served from the cache")
		}
	})
}

// BenchmarkPaint splices highlights into one styled line without breaking its escape codes: a find
// match, a selection and a hovered link on the longest line of the stress file, as docRow does per row.
func BenchmarkPaint(b *testing.B) {
	m := open(b, stress)
	line := slices.MaxFunc(m.doc.Lines, func(a, b string) int { return cmp.Compare(len(a), len(b)) })
	w := ansi.StringWidth(line)
	marks := []mark{{0, w / 4, styles.Match.On, styles.Match.Off}, {w / 3, w / 2, styles.Selection.On, styles.Selection.Off},
		{w / 2, w - 1, styles.Link.On, styles.Link.Off}}
	b.ReportAllocs()
	for b.Loop() {
		paint(line, marks)
	}
}
