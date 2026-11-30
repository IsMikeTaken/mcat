package theme

import (
	"fmt"
	"math"
	"regexp"
	"strconv"

	"charm.land/lipgloss/v2"
)

// Colours as the config writes them (#rgb, #rrggbb, an ANSI number, or hsl()), and the HSL and contrast
// arithmetic the built-in themes are made with.

var (
	// ColorValue matches #rgb, #rrggbb, or ANSI color numbers.
	ColorValue = regexp.MustCompile(`^(#[0-9a-fA-F]{3}|#[0-9a-fA-F]{6}|[0-9]{1,3})$`)
	hslValue   = regexp.MustCompile(`^hsl\(\s*(-?[0-9.]+)(?:deg)?\s*[, ]\s*([0-9.]+)%\s*[, ]\s*([0-9.]+)%\s*\)$`)
)

// ColorOf checks a config colour: hsl(h s% l%) or hsl(h, s%, l%) comes back as #rrggbb, the other forms as
// they are. ok is false for anything else.
func ColorOf(v string) (string, bool) {
	if ColorValue.MatchString(v) {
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
	return ToHex(HSLToRGB(math.Mod(math.Mod(h, 360)+360, 360), Clamp01(s/100), Clamp01(l/100)))
}

// legible is hsl(h, s, l), made lighter on a dark bg (darker on a light one) until it reads against bg
// at ratio or better.
func legible(h, s, l float64, bg string, ratio float64) string {
	step := 1.0
	if Luminance(RGBOf(bg)) > 0.18 {
		step = -1
	}
	for ; l >= 0 && l <= 100; l += step {
		if c := hsl(h, s, l); Contrast(c, bg) >= ratio {
			return c
		}
	}
	return hsl(h, s, l-step)
}

// RGBOf is a colour's red, green and blue, 0-1: hex, or an ANSI number in xterm's palette.
func RGBOf(v string) (r, g, b float64) {
	if v == "" {
		return 0, 0, 0
	}
	cr, cg, cb, _ := lipgloss.Color(v).RGBA()
	return float64(cr>>8) / 255, float64(cg>>8) / 255, float64(cb>>8) / 255
}

// ToHex formats normalized RGB components in [0, 1] as #rrggbb.
func ToHex(r, g, b float64) string {
	return fmt.Sprintf("#%02x%02x%02x", int(math.Round(r*255)), int(math.Round(g*255)), int(math.Round(b*255)))
}

// HSLToRGB converts HSL (hue in degrees, saturation and lightness in [0, 1]) to normalized RGB.
func HSLToRGB(h, s, l float64) (r, g, b float64) {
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

// Luminance and contrast are WCAG 2's relative luminance and contrast ratio (1 to 21).
func Luminance(r, g, b float64) float64 {
	lin := func(c float64) float64 {
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// Contrast returns the WCAG 2 contrast ratio (1 to 21) between two colors.
func Contrast(a, b string) float64 {
	la, lb := Luminance(RGBOf(a)), Luminance(RGBOf(b))
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// Clamp01 clamps f to the [0, 1] interval.
func Clamp01(f float64) float64 { return math.Max(0, math.Min(1, f)) }
