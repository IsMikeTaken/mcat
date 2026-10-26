package main

import (
	"testing"

	"mark2/internal/theme"
)

// Every theme builds, plain and on a 16-colour terminal, and markdown in it renders.
func TestEveryThemeRenders(t *testing.T) {
	md := "# Title\n\nText with `code` and a [link](x.md).\n\n> quote\n\n---\n\n- [x] done\n"
	for name, th := range theme.Builtin {
		for _, basic := range []bool{false, true} {
			st := theme.NewStyles(th, true, basic)
			if st.Markdown == nil || st.Syntax == nil {
				t.Fatalf("%s: no markdown or code style", name)
			}
			if _, err := renderMarkdown(md, st.Markdown, 60); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

var emberTokens, emberLightTokens = *theme.Builtin["ember"].Tokens, *theme.Builtin["ember-light"].Tokens
