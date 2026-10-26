package main

import (
	"testing"

	glamourstyles "charm.land/glamour/v2/styles"
	"github.com/alecthomas/chroma/v2"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
)

func TestBuiltInThemesAreValid(t *testing.T) {
	if len(themes) != 1+2*len(schemes) {
		t.Errorf("only %d built-in themes", len(themes))
	}
	for name, th := range themes {
		if _, ok := chromastyles.Registry[th.Code]; !ok && (th.Code != "" || th.Tokens == nil) {
			t.Errorf("%s: unknown code style %q", name, th.Code)
		}
		if _, ok := glamourstyles.DefaultStyles[th.Markdown]; !ok && (th.Markdown != "" || th.Tokens == nil) {
			t.Errorf("%s: unknown markdown style %q", name, th.Markdown)
		}
		for field, v := range th.fields() {
			if *v != "" && !colorValue.MatchString(*v) {
				t.Errorf("%s: %s %q", name, field, *v)
			}
		}
	}
}

// Every theme builds, plain and on a 16-colour terminal, and markdown in it renders.
func TestEveryThemeRenders(t *testing.T) {
	md := "# Title\n\nText with `code` and a [link](x.md).\n\n> quote\n\n---\n\n- [x] done\n"
	for name, th := range themes {
		for _, basic := range []bool{false, true} {
			st := NewStyles(th, true, basic)
			if st.Markdown == nil || st.Syntax == nil {
				t.Fatalf("%s: no markdown or code style", name)
			}
			if _, err := renderMarkdown(md, st.Markdown, 60); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

var emberTokens, emberLightTokens = *themes["ember"].Tokens, *themes["ember-light"].Tokens

// A designed theme's markdown and code come from its tokens; a copy with new colours derives them.
func TestDesignedThemes(t *testing.T) {
	st := NewStyles(themes["ember"], false, false)
	if !st.Generated || st.Syntax.Get(chroma.Keyword).Colour.String() != emberTokens.Syntax.Keyword {
		t.Errorf("ember is not drawn from its tokens: generated=%v keyword=%v", st.Generated, st.Syntax.Get(chroma.Keyword).Colour)
	}
	named := Theme{Palette: themes["orchid"].Palette, Markdown: "dracula", Code: "dracula"} // a palette, no tokens
	if NewStyles(named, false, false).Generated {
		t.Error("a theme with a named markdown style should keep it")
	}
	if k := named.tokens(); k.Accent != named.Accent || k.SelBg != named.Selection {
		t.Errorf("derived tokens lost the palette: %+v", k)
	}
	if b := NewStyles(themes["ember"], false, true); b.Code.Bg.on != "" || b.Markdown.Code.BackgroundColor != nil {
		t.Error("a 16-colour terminal should get no surfaces")
	}
}

// Every built-in theme reads well on the background it is made for (WCAG): body text at 12:1, muted
// text at 6:1, links, accents, code and states at 7:1 (AAA), comments at 4.5:1, faint text at 3:1, pane
// edges at 1.5:1, and text on every highlight at 7:1 (the status bar 6:1).
func TestBuiltInContrast(t *testing.T) {
	for name, sc := range schemes {
		for _, light := range []bool{false, true} {
			id, bg := name, hsl(sc.hue, sc.sat, 9)
			if light {
				id, bg = name+"-light", hsl(sc.hue, sc.sat, 98)
			}
			k := themes[id].tokens()
			if themes[id].light() != light {
				t.Errorf("%s: light() = %v", id, !light)
			}
			s := k.Syntax
			for want, roles := range map[float64]map[string]string{
				12: {"text": k.Text, "h1": k.H1},
				6:  {"muted": k.TextMuted},
				7: {"link": k.Link, "visited": k.LinkAlt, "accent": k.Accent, "accent 2": k.Accent2, "accent 3": k.Accent3,
					"inline code": k.CodeFg, "warning": k.Warning, "error": k.Error, "success": k.Success, "keyword": s.Keyword,
					"function": s.Func, "type": s.Type, "string": s.String, "builtin": s.Builtin},
				4.5: {"comment": s.Comment},
				3:   {"faint": k.TextFaint},
				1.5: {"border": k.Border, "code rail": k.BlockBorder},
			} {
				for role, v := range roles {
					if c := contrast(v, bg); c < want {
						t.Errorf("%s: %s %s is %.1f:1, want %.1f", id, role, v, c, want)
					}
				}
			}
			for role, p := range map[string][2]string{"selection": {k.SelFg, k.SelBg}, "match": {k.MatchFg, k.Match},
				"active match": {k.OnAccent, k.MatchActive}, "overlay title": {k.OnAccent, k.Accent}, "inline code": {k.CodeFg, k.CodeBg},
				"code block": {k.Text, k.BlockBg}, "status": {k.StatusFg, k.StatusBg}, "status key": {k.StatusKey, k.StatusBg}} {
				want := 7.0
				if role == "status" || role == "status key" {
					want = 6
				}
				if c := contrast(p[0], p[1]); c < want {
					t.Errorf("%s: %s %s on %s is %.1f:1", id, role, p[0], p[1], c)
				}
			}
		}
	}
}

func TestHSLColors(t *testing.T) {
	for in, want := range map[string]string{"hsl(0 100% 50%)": "#ff0000", "hsl(120, 100%, 25%)": "#008000", "hsl(240deg 100% 50%)": "#0000ff",
		"hsl(-120 100% 50%)": "#0000ff", "hsl(0 0% 100%)": "#ffffff", "#abc": "#abc", "42": "42"} {
		if got, ok := colorOf(in); !ok || got != want {
			t.Errorf("colorOf(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"hsl(0 120% 50%)", "hsl(0, 50, 50)", "blue", "hsl(1 2% 3%"} {
		if _, ok := colorOf(bad); ok {
			t.Errorf("colorOf(%q) should fail", bad)
		}
	}
}
