package theme

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Page supplies default cell colours underneath the reader's styled content.
type Page struct {
	Background, Foreground color.Color
}

// Page resolves the background and foreground colors for rendering against terminal.
func (t Theme) Page(terminal color.Color, basic bool) Page {
	k := t.Resolved()
	if k.Background == "" {
		return Page{}
	}
	bg := col(k.Background)
	dark := (uv.BackgroundColorEvent{Color: bg}).IsDark()
	if basic {
		return Page{Background: lipgloss.LightDark(dark)(ansi.BrightWhite, ansi.Black), Foreground: lipgloss.LightDark(dark)(ansi.Black, ansi.BrightWhite)}
	}
	if terminal != nil && (uv.BackgroundColorEvent{Color: terminal}).IsDark() == dark {
		// A small contribution from the actual terminal keeps the theme's contrast
		// and hue even when an explicit light or dark variant is selected.
		bg = lipgloss.Blend1D(8, bg, terminal)[1]
	}
	return Page{Background: bg, Foreground: col(k.Text)}
}

// Paint applies default page colors after composition so resets inside Markdown,
// highlighted code, and modal overlays all reveal the same page. Explicit cell colours win.
func (p Page) Paint(content string, width int) string {
	if p.Background == nil || width <= 0 {
		return content
	}
	parser := ansi.GetParser()
	defer ansi.PutParser(parser)
	var out strings.Builder
	out.Grow(len(content))
	defaults := uv.Style{Fg: p.Foreground, Bg: p.Background}
	for i, row := range strings.Split(content, "\n") {
		if i > 0 {
			out.WriteByte('\n')
		}
		var source, painted uv.Style
		out.WriteString(defaults.Diff(&painted))
		painted = defaults
		padding := max(0, width-ansi.StringWidth(row))
		for {
			escape := strings.IndexByte(row, 0x1b)
			if escape < 0 {
				out.WriteString(row)
				break
			}
			out.WriteString(row[:escape])
			row = row[escape:]
			seq, _, size, _ := ansi.DecodeSequence(row, 0, parser)
			if ansi.HasCsiPrefix(seq) && parser.Command() == 'm' {
				uv.ReadStyle(parser.Params(), &source)
				next := source
				if next.Bg == nil {
					next.Bg = defaults.Bg
				}
				if next.Fg == nil {
					next.Fg = defaults.Fg
				}
				out.WriteString(next.Diff(&painted))
				painted = next
			} else {
				out.WriteString(seq)
			}
			row = row[size:]
		}
		if padding > 0 {
			out.WriteString(defaults.Diff(&painted))
			out.WriteString(strings.Repeat(" ", padding))
		}
		out.WriteString(Reset)
	}
	return out.String()
}
