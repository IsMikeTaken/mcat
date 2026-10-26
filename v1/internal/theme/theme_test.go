package theme

import (
	"testing"

	chromastyles "github.com/alecthomas/chroma/v2/styles"
	glamourstyles "github.com/charmbracelet/glamour/styles"
)

func TestBuiltInThemesAreValid(t *testing.T) {
	if len(Builtin) != 1+2*len(schemes) {
		t.Errorf("only %d built-in themes", len(Builtin))
	}
	for name, th := range Builtin {
		if _, ok := chromastyles.Registry[th.Code]; !ok {
			t.Errorf("%s: unknown code style %q", name, th.Code)
		}
		if _, ok := glamourstyles.DefaultStyles[th.Markdown]; !ok {
			t.Errorf("%s: unknown markdown style %q", name, th.Markdown)
		}
		for field, v := range th.Fields() {
			if *v != "" && !colorValue.MatchString(*v) {
				t.Errorf("%s: %s %q", name, field, *v)
			}
		}
	}
}

// Every built-in theme reads well on the background it is made for: text at 12:1 or more, muted text
// at 6:1, accents and warnings at 7:1 (WCAG AAA), text on the selection at 7:1. mark2 checks the same schemes' full token sets.
func TestBuiltInContrast(t *testing.T) {
	for name, sc := range schemes {
		for _, light := range []bool{false, true} {
			id, bg := name, hsl(sc.hue, sc.sat, 9)
			if light {
				id, bg = name+"-light", hsl(sc.hue, sc.sat, 98)
			}
			p := Builtin[id].Palette
			if c := contrast(p.Text, bg); c < 12 {
				t.Errorf("%s: text %.1f:1", id, c)
			}
			for role, v := range map[string]string{"muted": p.Muted, "accent": p.Accent, "border_active": p.BorderActive, "warning": p.Warning} {
				if c := contrast(v, bg); c < 6 || role != "muted" && c < 7 {
					t.Errorf("%s: %s %s is %.1f:1", id, role, v, c)
				}
			}
			if c := contrast(p.Text, p.Selection); c < 7 {
				t.Errorf("%s: text on the selection %.1f:1", id, c)
			}
			for role, v := range map[string]string{"match": p.Match, "pill": p.Accent} { // highlights, text picked by onColor
				if c := contrast(onColor(v), v); c < 4.5 {
					t.Errorf("%s: text on the %s %s is %.1f:1", id, role, v, c)
				}
			}
		}
	}
	if got, ok := ColorOf("hsl(120, 100%, 25%)"); !ok || got != "#008000" {
		t.Errorf("colorOf hsl = %q %v", got, ok)
	}
}

// BenchmarkNewStyles is a theme step's fixed cost: compiling the next theme.
func BenchmarkNewStyles(b *testing.B) {
	t := Builtin["monochrome"]
	b.ReportAllocs()
	for b.Loop() {
		NewStyles(t)
	}
}

// BenchmarkColorOf is reading one hsl() colour from a config.
func BenchmarkColorOf(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		ColorOf("hsl(210, 40%, 55%)")
	}
}
