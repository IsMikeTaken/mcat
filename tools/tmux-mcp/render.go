package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"image/color"
	"io"
	"os/exec"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func rgb(c color.Color, fallback string) string {
	if c == nil {
		return fallback
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// The colours of a pane that sets none.
const (
	defaultFg = "#dedbd5"
	defaultBg = "#0b0d12"
)

// The size of a cell in pixels.
const cellW, cellH = 9, 18

// render draws captured pane text as a PNG. capture-pane -e retains SGR attributes and -N retains trailing
// cells; those are resolved before drawing, so wide glyphs keep their terminal positions.
func render(ctx context.Context, raw []byte, paneWidth int) ([]byte, error) {
	rows := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	w := 1
	for i, row := range rows {
		rows[i] = expandTabs(row, paneWidth)
		w = max(w, ansi.StringWidth(rows[i]))
	}
	if w > 500 || len(rows) > 240 {
		return nil, errors.New("pane exceeds the 500×240 capture limit")
	}
	grid := uv.NewScreenBuffer(w, len(rows))
	uv.NewStyledString(strings.Join(rows, "\n")).Draw(&grid, grid.Bounds())
	var svg bytes.Buffer
	fmt.Fprintf(&svg, "<svg xmlns='http://www.w3.org/2000/svg' width='%d' height='%d' font-family='monospace' font-size='15'><rect width='100%%' height='100%%' fill='%s'/>", w*cellW, len(rows)*cellH, defaultBg)
	// Paint backgrounds first so adjacent cells cannot cover a glyph's overhang.
	for _, draw := range []func(io.Writer, *uv.Cell, int, int){drawBackground, drawGlyph} {
		for y := range rows {
			for x := range w {
				if c := grid.CellAt(x, y); c != nil && c.Width > 0 {
					draw(&svg, c, x, y)
				}
			}
		}
	}
	svg.WriteString("</svg>")
	cmd := exec.CommandContext(ctx, "rsvg-convert")
	cmd.Stdin = &svg
	return cmd.Output()
}

// expandTabs puts spaces where tmux captured cursor movement across blank cells as horizontal tabs. It
// follows terminal tab stops, measuring visible cells through SGR sequences.
func expandTabs(row string, paneWidth int) string {
	// A later repaint can overwrite all but one cell of a stored tab.
	// Keep room for the visible suffix, including one cell for each tab.
	spare := max(0, paneWidth-ansi.StringWidth(row)-strings.Count(row, "\t"))
	var out strings.Builder
	col := 0
	for i, part := range strings.Split(row, "\t") {
		if i > 0 {
			n := min(8-col%8, 1+spare)
			spare -= n - 1
			out.WriteString(strings.Repeat(" ", n))
			col += n
		}
		out.WriteString(part)
		col += ansi.StringWidth(part)
	}
	return out.String()
}

func drawBackground(svg io.Writer, c *uv.Cell, x, y int) {
	back := rgb(c.Style.Bg, defaultBg)
	if c.Style.Attrs&uv.AttrReverse != 0 {
		back = rgb(c.Style.Fg, defaultFg)
	}
	if back != defaultBg {
		fmt.Fprintf(svg, "<rect x='%d' y='%d' width='%d' height='%d' fill='%s'/>", x*cellW, y*cellH, c.Width*cellW, cellH, back)
	}
}

func drawGlyph(svg io.Writer, c *uv.Cell, x, y int) {
	if c.Style.Attrs&uv.AttrConceal != 0 {
		return
	}
	fg := rgb(c.Style.Fg, defaultFg)
	if c.Style.Attrs&uv.AttrReverse != 0 {
		fg = rgb(c.Style.Bg, defaultBg)
	}
	var attrs string
	if c.Style.Attrs&uv.AttrFaint != 0 {
		attrs += " opacity='0.6'"
	}
	if c.Style.Attrs&uv.AttrBold != 0 {
		attrs += " font-weight='bold'"
	}
	if c.Style.Attrs&uv.AttrItalic != 0 {
		attrs += " font-style='italic'"
	}
	if c.Style.Underline != 0 {
		fmt.Fprintf(svg, "<path d='M%d %dh%d' stroke='%s'/>", x*cellW, (y+1)*cellH-2, c.Width*cellW, fg)
	}
	if strings.TrimSpace(c.Content) != "" {
		fmt.Fprintf(svg, "<text x='%d' y='%d' fill='%s'%s>%s</text>", x*cellW, y*cellH+14, fg, attrs, html.EscapeString(c.Content))
	}
}
