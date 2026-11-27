package main

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"image/color"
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

// capture-pane -e retains SGR attributes and -N retains trailing cells.
// Resolve those cells before drawing so wide glyphs keep their terminal positions.
func render(ctx context.Context, raw []byte, paneWidth int) ([]byte, error) {
	screen := strings.TrimSuffix(string(raw), "\n")
	rows := strings.Split(screen, "\n")
	w := 1
	for i, row := range rows {
		// tmux may capture cursor movement across blank cells as horizontal tabs.
		// Expand at terminal tab stops, measuring visible cells through SGR sequences.
		if strings.ContainsRune(row, '\t') {
			var expanded strings.Builder
			col := 0
			// A later repaint can overwrite all but one cell of a stored tab.
			// Keep room for the visible suffix, including one cell for each tab.
			spare := max(0, paneWidth-ansi.StringWidth(row)-strings.Count(row, "\t"))
			parts := strings.Split(row, "\t")
			for j, part := range parts {
				if j > 0 {
					n := min(8-col%8, 1+spare)
					spare -= n - 1
					expanded.WriteString(strings.Repeat(" ", n))
					col += n
				}
				expanded.WriteString(part)
				col += ansi.StringWidth(part)
			}
			row = expanded.String()
			rows[i] = row
		}
		w = max(w, ansi.StringWidth(row))
	}
	if w > 500 || len(rows) > 240 {
		return nil, fmt.Errorf("pane exceeds the 500×240 capture limit")
	}
	grid := uv.NewScreenBuffer(w, len(rows))
	uv.NewStyledString(strings.Join(rows, "\n")).Draw(&grid, grid.Bounds())
	const bg = "#0b0d12"
	const cw, ch = 9, 18
	var svg bytes.Buffer
	fmt.Fprintf(&svg, "<svg xmlns='http://www.w3.org/2000/svg' width='%d' height='%d' font-family='monospace' font-size='15'><rect width='100%%' height='100%%' fill='%s'/>", w*cw, len(rows)*ch, bg)
	// Paint backgrounds first so adjacent cells cannot cover a glyph's overhang.
	for y := range rows {
		for x := range w {
			c := grid.CellAt(x, y)
			if c == nil || c.Width < 1 {
				continue
			}
			back := rgb(c.Style.Bg, bg)
			if c.Style.Attrs&uv.AttrReverse != 0 {
				back = rgb(c.Style.Fg, "#dedbd5")
			}
			if back != bg {
				fmt.Fprintf(&svg, "<rect x='%d' y='%d' width='%d' height='%d' fill='%s'/>", x*cw, y*ch, c.Width*cw, ch, back)
			}
		}
	}
	for y := range rows {
		for x := range w {
			c := grid.CellAt(x, y)
			if c == nil || c.Width < 1 || c.Style.Attrs&uv.AttrConceal != 0 {
				continue
			}
			fg := rgb(c.Style.Fg, "#dedbd5")
			if c.Style.Attrs&uv.AttrReverse != 0 {
				fg = rgb(c.Style.Bg, bg)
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
				fmt.Fprintf(&svg, "<path d='M%d %dh%d' stroke='%s'/>", x*cw, (y+1)*ch-2, c.Width*cw, fg)
			}
			if strings.TrimSpace(c.Content) != "" {
				fmt.Fprintf(&svg, "<text x='%d' y='%d' fill='%s'%s>%s</text>", x*cw, y*ch+14, fg, attrs, html.EscapeString(c.Content))
			}
		}
	}
	svg.WriteString("</svg>")
	cmd := exec.CommandContext(ctx, "rsvg-convert")
	cmd.Stdin = &svg
	return cmd.Output()
}
