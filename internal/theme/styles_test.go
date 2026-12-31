package theme

import "testing"

// What marks a place in the document has to be visible in every theme, also what is underlined.
func TestMarksAreStyled(t *testing.T) {
	for name, th := range Builtin {
		st := NewStyles(th, true, false)
		for what, s := range map[string]SGR{
			"the current match": st.Doc.Current, "a match": st.Doc.Match, "the picked link": st.Doc.Link, "a selection": st.Doc.Selection,
		} {
			if s.On == "" || s.Off == "" {
				t.Errorf("%s: %s has no style: %q", name, what, s)
			}
		}
		if st.Doc.Current == st.Doc.Match {
			t.Errorf("%s: the current match looks like the others", name)
		}
	}
}
