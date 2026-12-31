package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/theme"
)

// openChooser opens the theme popup on the theme the draft is based on, in its group.
func (c *configModel) openChooser() {
	c.chooseFilter = newThemeFilter()
	list := c.choices("from")
	c.chooseGroups = themeGroups(c.s.Themes, func(n string) bool { return slices.Contains(list, n) })
	c.chooseSw = map[string]string{}
	for _, n := range list {
		c.chooseSw[n] = theme.Swatch(c.s.Themes[n])
	}
	c.chooseG, c.chooseCur = 0, 0
	for g := len(c.chooseGroups) - 1; g >= 0; g-- {
		if i := slices.Index(c.chooseGroups[g], c.from); i >= 0 {
			c.chooseG, c.chooseCur = g, i
		}
	}
	c.choosing, c.chooseOld = true, [3]string{c.from, c.markdown, c.code}
}

// chooseKey moves through the theme popup; the draft follows the cursor, so the preview shows each theme.
func (c *configModel) chooseKey(s string) tea.Cmd {
	list := c.chooseFilter.names(c.chooseGroups[c.chooseG])
	switch s {
	case "up", "k", "down", "j":
		if len(list) > 0 {
			d := 1
			if s == "up" || s == "k" {
				d = -1
			}
			c.chooseCur = (c.chooseCur + d + len(list)) % len(list)
		}
	case "left", "h", "shift+tab", "right", "l", "tab":
		d := 1
		if s == "left" || s == "h" || s == "shift+tab" {
			d = -1
		}
		c.chooseG = (c.chooseG + d + len(c.chooseGroups)) % len(c.chooseGroups)
		c.chooseFilter.apply(c.chooseGroups[c.chooseG])
		c.chooseCur = max(slices.Index(c.chooseFilter.names(c.chooseGroups[c.chooseG]), c.from), 0)
	case "enter", "space":
		if len(list) == 0 {
			return nil
		}
		c.choosing = false
		return nil
	case "esc", "q":
		c.choosing = false
		c.setFrom(c.chooseOld[0])
		c.markdown, c.code = c.chooseOld[1], c.chooseOld[2]
		return c.restyle()
	default:
		return nil
	}
	return c.previewChoice()
}

func (c *configModel) previewChoice() tea.Cmd {
	if list := c.chooseFilter.names(c.chooseGroups[c.chooseG]); len(list) > 0 && list[c.chooseCur] != c.from {
		c.setFrom(list[c.chooseCur])
	}
	return c.restyle()
}
