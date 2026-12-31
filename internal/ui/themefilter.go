package ui

import (
	"fmt"
	"io"
	"slices"
	"strings"

	blist "charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// themeFilter uses the same Bubbles fuzzy ranking in both live theme previews.
type themeFilter struct {
	layers  *lipgloss.Compositor
	x, y    int
	input   textinput.Model
	typing  bool
	matches []string
	list    *blist.Model
	items   []string
}

func newThemeFilter() themeFilter {
	input := textinput.New()
	input.Prompt = "/ "
	input.Placeholder = "Filter themes"
	input.SetStyles(styles.Find)
	return themeFilter{input: input}
}

func (f *themeFilter) names(all []string) []string {
	if f.input.Value() == "" {
		return all
	}
	return f.matches
}

func (f *themeFilter) apply(all []string) {
	f.matches = nil
	for _, match := range blist.DefaultFilter(f.input.Value(), all) {
		f.matches = append(f.matches, all[match.Index])
	}
}

func (f *themeFilter) update(msg tea.Msg, all []string) {
	f.input, _ = f.input.Update(msg)
	f.apply(all)
}

func (f *themeFilter) handle(k tea.KeyMsg, all []string) bool {
	if !f.typing {
		if k.String() != "/" {
			return false
		}
		f.typing = true
		f.input.Focus()
		return true
	}
	switch k.String() {
	case "esc":
		f.input.SetValue("")
		f.typing = false
		f.input.Blur()
	case "enter":
		f.typing = false
		f.input.Blur()
	case "up", "down":
		return false
	default:
		f.update(k, all)
	}
	return true
}
func (f *themeFilter) label() string {
	if f.typing || f.input.Value() != "" {
		return f.input.View()
	}
	return ""
}

type swatchDelegate struct {
	swatches map[string]string
	width    int
}

func (d swatchDelegate) Height() int                          { return 1 }
func (d swatchDelegate) Spacing() int                         { return 0 }
func (d swatchDelegate) Update(tea.Msg, *blist.Model) tea.Cmd { return nil }
func (d swatchDelegate) Render(out io.Writer, list blist.Model, i int, item blist.Item) {
	name := item.FilterValue()
	label := styles.Muted.Wrap("  " + pad(name, d.width))
	if list.Index() == i {
		label = styles.List.Cursor.Wrap("› " + pad(name, d.width))
	}
	_, _ = fmt.Fprint(out, label+d.swatches[name])
}

func (f *themeFilter) rows(names []string, swatches map[string]string, width, height, cur int) []string {
	delegate := swatchDelegate{swatches, width}
	if f.list == nil {
		l := blist.New(nil, delegate, width+18, height)
		l.SetShowHelp(false)
		l.SetShowTitle(false)
		l.SetShowStatusBar(false)
		l.SetShowPagination(false)
		l.SetFilteringEnabled(false)
		f.list = &l
	}
	if !slices.Equal(f.items, names) {
		items := make([]blist.Item, len(names))
		for i, name := range names {
			items[i] = listItem(name)
		}
		f.list.SetItems(items)
		f.items = slices.Clone(names)
	}
	f.list.SetDelegate(delegate)
	f.list.SetSize(width+18, height)
	f.list.Select(cur)
	return strings.Split(f.list.View(), "\n")
}
