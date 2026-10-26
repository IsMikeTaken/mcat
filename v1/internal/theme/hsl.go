package theme

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Colours as the config writes them (#rgb, #rrggbb, an ANSI number, or hsl()), and the HSL and contrast
// arithmetic the built-in themes are made with.

var (
	colorValue = regexp.MustCompile(`^(#[0-9a-fA-F]{3}|#[0-9a-fA-F]{6}|[0-9]{1,3})$`)
	hslValue   = regexp.MustCompile(`^hsl\(\s*(-?[0-9.]+)(?:deg)?\s*[, ]\s*([0-9.]+)%\s*[, ]\s*([0-9.]+)%\s*\)$`)
)

// ColorOf checks a config colour: hsl(h s% l%) or hsl(h, s%, l%) comes back as #rrggbb, the other forms as
// they are. ok is false for anything else.
func ColorOf(v string) (string, bool) {
	if colorValue.MatchString(v) {
		return v, true
	}
	m := hslValue.FindStringSubmatch(v)
	if m == nil {
		return v, false
	}
	h, _ := strconv.ParseFloat(m[1], 64)
	s, _ := strconv.ParseFloat(m[2], 64)
	l, _ := strconv.ParseFloat(m[3], 64)
	if s > 100 || l > 100 {
		return v, false
	}
	return hsl(h, s, l), true
}

// hsl is a colour from hue (degrees) and saturation and lightness (0-100), as #rrggbb.
func hsl(h, s, l float64) string {
	return toHex(hslToRGB(math.Mod(math.Mod(h, 360)+360, 360), clamp01(s/100), clamp01(l/100)))
}

// legible is hsl(h, s, l), made lighter on a dark bg (darker on a light one) until it reads against bg
// at ratio or better.
func legible(h, s, l float64, bg string, ratio float64) string {
	step := 1.0
	if luminance(rgbOf(bg)) > 0.18 {
		step = -1
	}
	for ; l >= 0 && l <= 100; l += step {
		if c := hsl(h, s, l); contrast(c, bg) >= ratio {
			return c
		}
	}
	return hsl(h, s, l-step)
}

// rgbOf is a colour's red, green and blue, 0-1. Only hex: mark makes its themes in hex and measures
// nothing else (an ANSI number is black here).
func rgbOf(v string) (r, g, b float64) {
	if len(v) == 4 && v[0] == '#' {
		v = string([]byte{'#', v[1], v[1], v[2], v[2], v[3], v[3]})
	}
	n, err := strconv.ParseUint(v[min(1, len(v)):], 16, 32)
	if err != nil || len(v) != 7 {
		return 0, 0, 0
	}
	return float64(n>>16) / 255, float64(n>>8&0xff) / 255, float64(n&0xff) / 255
}

func toHex(r, g, b float64) string {
	return fmt.Sprintf("#%02x%02x%02x", int(math.Round(r*255)), int(math.Round(g*255)), int(math.Round(b*255)))
}

func hslToRGB(h, s, l float64) (r, g, b float64) {
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	return r + m, g + m, b + m
}

// luminance and contrast are WCAG 2's relative luminance and contrast ratio (1 to 21).
func luminance(r, g, b float64) float64 {
	lin := func(c float64) float64 {
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func contrast(a, b string) float64 {
	la, lb := luminance(rgbOf(a)), luminance(rgbOf(b))
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func clamp01(f float64) float64 { return math.Max(0, math.Min(1, f)) }

// onColor is the text colour that reads on background c: black, or white on a dark hex colour.
func onColor(c string) string {
	if strings.HasPrefix(c, "#") && contrast("#ffffff", c) > contrast("#000000", c) {
		return "#ffffff"
	}
	return "#000000"
}
