package ui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/IsMikeTaken/mcat/internal/theme"
)

// decision shares button rendering and navigation. Callers apply the result so
// draft files and configuration writes stay in the existing persistence paths.
func decision(yes, no string, initial bool, st theme.Styles) *huh.Confirm {
	field := huh.NewConfirm().Affirmative(yes).Negative(no).Value(&initial)
	field.WithKeyMap(huh.NewDefaultKeyMap())
	field.WithTheme(huh.ThemeFunc(func(dark bool) *huh.Styles {
		t := huh.ThemeBase(dark)
		t.Focused.Base = lipgloss.NewStyle()
		t.Focused.FocusedButton = st.Button
		t.Focused.BlurredButton = st.ButtonIdle
		return t
	}))
	field.Focus()
	return field
}
func decisionKey(field *huh.Confirm, k tea.KeyMsg, yes, no string) string {
	switch k.String() {
	case "enter":
		if field.GetValue().(bool) {
			return yes
		}
		return no
	case "left", "right", "h", "l":
		field.Update(k)
	}
	return k.String()
}
