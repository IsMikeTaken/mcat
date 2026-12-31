package ui

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/doc"
)

// The settings of the open file: changed here they show at once; "save" writes them as a files: entry.

var widthChoices = []int{-1, 0, 72, 88, 100, 120}

func cycled[T comparable](choices []T, current T, d int) T {
	i := slices.Index(choices, current)
	return choices[(max(i, 0)+d+len(choices))%len(choices)]
}

// fileSettings lists what can be set for the open file; left, right and enter change a value.
func (m *model) fileSettings() tea.Cmd {
	path := m.doc.Path
	abs, _ := filepath.Abs(path)
	ext := filepath.Ext(path)
	kind := "*" + ext
	if ext == "" {
		kind = config.MatchFile(filepath.Base(path))
	}
	onlyFile, saveTo := true, config.Local
	c := &chooser{title: "Settings · " + filepath.Base(path), headers: []string{"Setting", "Value"}}
	onOff := map[bool]string{true: "on", false: "off"}
	fill := func() {
		v := m.viewOf(path)
		view, width, scope := "rendered", "as configured", "this file"
		if v.Source {
			view = "source"
		}
		switch w := m.ruleWidth(path); {
		case w == 0:
			width = "full"
		case w > 0:
			width = strconv.Itoa(w)
		}
		if !onlyFile {
			scope = "files like " + kind
		}
		m.setRows(c, [][]string{
			{"view", view},
			{"line numbers", onOff[v.Numbers]},
			{"width", width},
			{"read as", cmp.Or(v.As, "its name says")},
			{"save for", scope},
			{"save in", config.TildePath(saveTo)},
			{"save", "enter writes these settings"},
		}, "")
	}
	// again renders the file with the change and shows the list again.
	again := func() tea.Cmd { fill(); return nil }
	c.cycle = func(i, d int) tea.Cmd {
		switch c.rows[i][0] {
		case "view":
			m.setView(func(v *doc.View) { v.Source = !v.Source })
		case "line numbers":
			m.setView(func(v *doc.View) { v.Numbers = !v.Numbers })
		case "width":
			if w := cycled(widthChoices, m.ruleWidth(path), d); w < 0 {
				delete(m.widths, path)
			} else {
				m.widths[path] = w
			}
			m.ruleW = m.ruleWidth(path)
			m.stale = true
		case "read as":
			m.setView(func(v *doc.View) { v.As = cycled(append([]string{""}, doc.Formats...), v.As, d) })
		case "save for":
			onlyFile = !onlyFile
		case "save in":
			saveTo = cycled([]string{config.Local, config.Path()}, saveTo, d)
		}
		return again()
	}
	c.enter = func(i int) tea.Cmd {
		if i < 0 || c.rows[i][0] != "save" {
			return c.cycle(max(i, 0), 1)
		}
		v, width := m.viewOf(path), m.ruleWidth(path)
		match := kind
		if onlyFile {
			match = config.MatchFile(abs)
			if rel := m.relativeTo(".", abs); saveTo == config.Local && !filepath.IsAbs(rel) {
				match = config.MatchFile(rel)
			}
		}
		file := saveTo
		m.closeChooser()
		return func() tea.Msg {
			err := config.SetRule(file, match, func(r *config.Rule) {
				r.As, r.View = v.As, "rendered"
				if v.Source {
					r.View = "source"
				}
				r.LineNumbers = &v.Numbers
				r.MaxWidth = nil
				if width >= 0 {
					r.MaxWidth = &width
				}
			})
			return ConfigSavedMsg{what: "settings for " + filepath.Base(match), path: file, err: err, forget: path}
		}
	}
	fill()
	return m.choose(c)
}

// relativeTo is abs from dir when it is inside it, else abs.
func (m *model) relativeTo(dir, abs string) string {
	root, err := filepath.Abs(dir)
	if err != nil {
		return abs
	}
	if rel, err := filepath.Rel(root, abs); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	return abs
}
