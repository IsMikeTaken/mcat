package ui

import (
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/theme"
)

// themeGroups sorts the themes into the picker's groups: dark, light, and your own. monochrome suits
// both of the first two. Themes keep(name) refuses are left out.
func themeGroups(ts map[string]theme.Theme, keep func(string) bool) [3][]string {
	g := [3][]string{{"monochrome"}, {"monochrome"}, nil}
	for _, n := range config.ThemeNames(ts) {
		_, builtIn := theme.Builtin[n]
		switch {
		case keep != nil && !keep(n):
		case !builtIn:
			g[2] = append(g[2], n)
		case n == "monochrome":
		case ts[n].IsLight():
			g[1] = append(g[1], n)
		default:
			g[0] = append(g[0], n)
		}
	}
	return g
}

// pickKey drives the theme picker: moving previews a theme at once, enter keeps it, esc goes back.
func (m *model) pickKey(k tea.KeyMsg) {
	n, p := m.keys.Nav, m.keys.Picker
	previous := m.themeFilter.input.Value()
	if m.themeFilter.handle(k, m.groups[m.pickGroup]) {
		if previous != m.themeFilter.input.Value() {
			m.pickCur = 0
			m.previewPick()
		}
		return
	}
	list := m.themeFilter.names(m.groups[m.pickGroup])
	switch {
	case key.Matches(k, p.NextGroup, p.PrevGroup):
		d := 1
		if key.Matches(k, p.PrevGroup) {
			d = -1
		}
		m.selectPickGroup((m.pickGroup + d + len(m.groups)) % len(m.groups))
	case key.Matches(k, n.Up, n.Down) && len(list) > 0:
		d := 1
		if key.Matches(k, n.Up) {
			d = -1
		}
		m.pickCur = (m.pickCur + d + len(list)) % len(list)
		m.previewPick()
	case key.Matches(k, n.Open) || k.String() == "enter":
		m.applyPick()
	case key.Matches(k, m.keys.Global.Clear, m.keys.Global.Theme) || k.String() == "esc":
		m.cancelPick()
	}
}

func (m *model) applyPick() {
	list := m.themeFilter.names(m.groups[m.pickGroup])
	if len(list) == 0 {
		return
	}
	m.picking = false
	m.msg = "theme: " + m.themeName
	if path, name := m.cfgFile, m.themeName; path != "" && name != m.savedName { // remembered for next time
		m.cmds = append(m.cmds, func() tea.Msg {
			return ConfigSavedMsg{what: "theme " + name, path: path, err: config.Set(path, []string{"theme", "name"}, name)}
		})
	}
}

func (m *model) cancelPick() {
	m.picking = false
	if m.themeName != m.savedName {
		m.setTheme(m.saved, m.savedName)
	}
}

func (m *model) selectPickGroup(g int) {
	m.pickGroup = g
	m.themeFilter.apply(m.groups[g])
	m.pickCur = max(slices.Index(m.themeFilter.names(m.groups[g]), m.themeName), 0)
	m.previewPick()
}

// previewPick applies the theme under the picker's cursor, if its group has any.
func (m *model) previewPick() {
	if list := m.themeFilter.names(m.groups[m.pickGroup]); len(list) > 0 && list[m.pickCur] != m.themeName {
		m.setTheme(m.themes[list[m.pickCur]], list[m.pickCur])
	}
}

// openPicker opens the theme picker on the current theme, in its group.
func (m *model) openPicker() {
	m.themeFilter = newThemeFilter()
	m.picking, m.saved, m.savedName = true, m.theme, m.themeName
	m.pickGroup, m.pickCur = findTheme(m.groups, m.themeName)
}

// findTheme is the first group that has a theme and its place there; the first place of all if none has.
func findTheme(groups [3][]string, name string) (group, at int) {
	for g, names := range groups {
		if i := slices.Index(names, name); i >= 0 {
			return g, i
		}
	}
	return 0, 0
}
