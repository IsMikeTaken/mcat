package ui

import (
	"fmt"
	"math"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/theme"
)

// colorPicker edits one colour: hue, saturation and lightness sliders, a hex field and swatches.
// The colours it shows are the ones being picked, not the theme's, so it draws them itself (cellCh).
type colorPicker struct {
	name, old string // the field and its colour when the picker opened
	h, s, l   float64
	row       int // 0-2 the sliders, 3 the hex field, 4 the swatches
	hex       textinput.Model
	swatches  []string
	sw        int
	bw        int    // slider width, set by lines
	against   string // contrast is measured against this colour
	againstOf string // and says what it is
}

const (
	pickH, pickS, pickL, pickHex, pickSwatch = 0, 1, 2, 3, 4
	barX                                     = 6 // where a slider's bar starts: the rail, then "H ◂ "
)

// ansi16 are the terminal's 16 colours by number: they show in its own palette.
var ansi16 = []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15"}

func newColorPicker(name, value, fallback string, swatches []string, against, againstOf string) *colorPicker {
	c := &colorPicker{name: name, old: value, swatches: swatches, against: against, againstOf: againstOf}
	c.hex = textinput.New()
	c.hex.Prompt, c.hex.CharLimit = "", 7
	c.hex.SetStyles(styles.Find)
	start := value
	if start == "" {
		start = fallback
	}
	c.set(start)
	return c
}

// value is the colour as it goes in the config: the hex field when it's valid, which keeps an ANSI number
// as a number; otherwise the sliders.
func (c *colorPicker) value() string {
	if v := c.hex.Value(); theme.ColorValue.MatchString(v) {
		return v
	}
	return theme.ToHex(theme.HSLToRGB(c.h, c.s, c.l))
}

// set moves the sliders and the hex field to v: hex or an ANSI number.
func (c *colorPicker) set(v string) {
	r, g, b := theme.RGBOf(v)
	c.h, c.s, c.l = rgbToHSL(r, g, b)
	c.hex.SetValue(v)
}

func (c *colorPicker) slid() { c.hex.SetValue(theme.ToHex(theme.HSLToRGB(c.h, c.s, c.l))) }

// key handles a key; done reports the picker closing, keep whether the colour is kept.
func (c *colorPicker) key(k tea.KeyPressMsg) (done, keep bool, cmd tea.Cmd) {
	step := 1.0
	if strings.HasPrefix(k.String(), "shift+") {
		step = 10
	}
	switch s := strings.TrimPrefix(k.String(), "shift+"); {
	case s == "esc":
		return true, false, nil
	case s == "enter":
		return true, true, nil
	case s == "up" || (s == "k" && c.row != pickHex):
		c.row = max(c.row-1, 0)
	case s == "down" || s == "tab" || (s == "j" && c.row != pickHex):
		c.row = min(c.row+1, pickSwatch)
	case c.row == pickHex:
		c.hex.Focus()
		var cmd tea.Cmd
		c.hex, cmd = c.hex.Update(k)
		if v := c.hex.Value(); theme.ColorValue.MatchString(v) {
			r, g, b := theme.RGBOf(v)
			c.h, c.s, c.l = rgbToHSL(r, g, b)
		}
		return false, false, cmd
	case s == "left" || s == "h" || s == "right" || s == "l":
		d := step
		if s == "left" || s == "h" {
			d = -step
		}
		switch c.row {
		case pickH:
			c.h = math.Mod(c.h+d+360, 360)
		case pickS:
			c.s = theme.Clamp01(c.s + d/100)
		case pickL:
			c.l = theme.Clamp01(c.l + d/100)
		case pickSwatch:
			c.sw = (c.sw + int(d) + 10*len(c.swatches)) % len(c.swatches)
			c.set(c.swatches[c.sw])
			return false, false, nil
		}
		c.slid()
	}
	c.hex.Blur()
	return false, false, nil
}

// click sets the slider in row from a click at column x of its bar.
func (c *colorPicker) click(row, x int) {
	f := theme.Clamp01(float64(x) / float64(max(c.bw-1, 1)))
	switch row {
	case pickH:
		c.h = f * 359
	case pickS:
		c.s = f
	case pickL:
		c.l = f
	default:
		return
	}
	c.row = row
	c.slid()
}

// lines draws the picker, w cells wide: rows 2-4 are the sliders, their bars starting at column barX.
func (c *colorPicker) lines(w int) []string {
	c.bw = max(w-barX-8, 12) // " ▸ 360°" after the bar
	cur := c.value()
	out := []string{
		styles.Accent.Wrap(c.name) + styles.Muted.Wrap("   was ") + swatchOf(c.old, 4) + styles.Muted.Wrap("  now ") + swatchOf(cur, 4) + "  " + styles.Text.Wrap(cur),
		"",
	}
	bar := func(row int, label string, at float64, color func(f float64) string, shown string) string {
		canvas := lipgloss.NewCanvas(c.bw, 1)
		pos := int(math.Round(at * float64(c.bw-1)))
		for i := range c.bw {
			ch := " "
			if i == pos {
				ch = "▲"
			}
			v := color(float64(i) / float64(c.bw-1))
			canvas.SetCell(i, 0, &uv.Cell{Content: ch, Width: 1, Style: uv.Style{Fg: lipgloss.Color(swatchText(v)), Bg: lipgloss.Color(v)}})
		}
		mark := "  "
		if c.row == row {
			mark = styles.List.Rail + " "
		}
		return mark + styles.Muted.Wrap(label+" ◂ ") + canvas.Render() + styles.Muted.Wrap(" ▸ ") + styles.Text.Wrap(shown)
	}
	out = append(out,
		bar(pickH, "H", c.h/359, func(f float64) string { return theme.ToHex(theme.HSLToRGB(f*359, max(c.s, 0.5), 0.5)) }, fmt.Sprintf("%3.0f°", c.h)),
		bar(pickS, "S", c.s, func(f float64) string { return theme.ToHex(theme.HSLToRGB(c.h, f, c.l)) }, fmt.Sprintf("%3.0f%%", c.s*100)),
		bar(pickL, "L", c.l, func(f float64) string { return theme.ToHex(theme.HSLToRGB(c.h, c.s, f)) }, fmt.Sprintf("%3.0f%%", c.l*100)),
		"",
	)
	hexMark := "  "
	if c.row == pickHex {
		hexMark = styles.List.Rail + " "
	}
	ratio := theme.Contrast(cur, c.against)
	verdict := styles.Success.Wrap("✓ readable")
	if ratio < 4.5 {
		verdict = styles.Warning.Wrap("! low contrast")
	}
	out = append(out, hexMark+styles.Muted.Wrap("hex  ")+pad(c.hex.View(), 10)+styles.Muted.Wrap(fmt.Sprintf("  %.1f:1 on %s ", ratio, c.againstOf))+verdict, "")
	swMark := "  "
	if c.row == pickSwatch {
		swMark = styles.List.Rail + " "
	}
	var sw strings.Builder
	for i, v := range c.swatches {
		ch := "  "
		if c.row == pickSwatch && i == c.sw {
			ch = "◆ "
		}
		sw.WriteString(cellCh(v, ch))
	}
	out = append(out, swMark+styles.Muted.Wrap("swatches  ")+sw.String(), lipgloss.NewStyle().Foreground(lipgloss.Color(cur)).Background(lipgloss.Color(c.against)).Padding(0, 1).Render("Aa · Sample text")+"  "+styles.Muted.Wrap("ctrl+y copy hex"))
	return out
}

// swatchOf is w cells of colour v; cellCh one cell of it with ch on top.
func swatchOf(v string, w int) string { return cellCh(v, strings.Repeat(" ", w)) }

func cellCh(v, ch string) string {
	if v == "" {
		return styles.Faint.Wrap(strings.Repeat("·", ansi.StringWidth(ch)))
	}
	return lipgloss.NewStyle().Background(lipgloss.Color(v)).Foreground(lipgloss.Color(swatchText(v))).Render(ch)
}

func swatchText(v string) string {
	r, g, b := theme.RGBOf(v)
	if theme.Luminance(r, g, b) < 0.4 {
		return "#ffffff"
	}
	return "#000000"
}

// rgbToHSL and hslToRGB convert between red-green-blue and hue (degrees)-saturation-lightness, all 0-1 but hue.
func rgbToHSL(r, g, b float64) (h, s, l float64) {
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (hi + lo) / 2
	if hi == lo {
		return 0, 0, l
	}
	d := hi - lo
	s = d / (1 - math.Abs(2*l-1))
	switch hi {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return math.Mod(h*60+360, 360), s, l
}
