package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/keys"
	"github.com/IsMikeTaken/mcat/internal/theme"
)

func (c *configModel) formW() int {
	switch {
	case c.w >= 124:
		return 62
	case c.w >= 100:
		return 46
	}
	return c.w
}

// previewRect is where the preview draws: right of the form, or under it on a narrow terminal.
func (c *configModel) previewRect() (x, y, w, h int) {
	bodyH := max(c.h-4, 4)
	if fw := c.formW(); fw < c.w {
		return fw + 1, 3, c.w - fw - 1, bodyH - 1
	}
	if c.h < 24 {
		if c.previewOnly {
			return 0, 3, c.w, max(bodyH-1, 1)
		}
		return 0, c.h + 1, c.w, max(bodyH-1, 1)
	}
	formH := max(bodyH/2, 8)
	return 0, 2 + formH + 1, c.w, max(bodyH-formH-1, 3)
}

func (c *configModel) formH() int {
	bodyH := max(c.h-4, 4)
	if c.formW() < c.w {
		return bodyH
	}
	if c.h < 24 {
		return bodyH
	}
	return max(bodyH/2, 8)
}

// compactPreview reports that the preview has the whole of a small terminal, instead of the form.
func (c *configModel) compactPreview() bool { return c.previewOnly && c.w < 100 && c.h < 24 }

func (c *configModel) View() tea.View {
	v := tea.NewView(c.view())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (c *configModel) recovery() *huh.Confirm {
	if c.recoveryPrompt == nil {
		if c.found != nil {
			c.recoveryPrompt = decision("Restore", "Discard", true, c.chrome)
		} else {
			c.recoveryPrompt = decision("Remove", "Keep", false, c.chrome)
		}
	}
	return c.recoveryPrompt
}

func (c *configModel) view() string {
	if c.w < minW || c.h < minH {
		return pad("mcat --config needs at least 40×10", c.w)
	}
	out := make([]string, c.h)
	state := c.chrome.Faint.Wrap("saved ")
	if n := len(c.changes()); n > 0 {
		state = c.chrome.Warning.Wrap(fmt.Sprintf("● %d unsaved ", n))
	}
	head := c.chrome.Accent.Wrap(" mcat config ")
	path := config.TildePath(c.path)
	room := c.w - lipgloss.Width(head) - lipgloss.Width(state) - 1
	if width := lipgloss.Width(path); width > room {
		path = ansi.TruncateLeft(path, width-room+1, "…")
	}
	head += c.chrome.Text.Wrap(path)
	if c.over != "" {
		head += c.chrome.Muted.Wrap(" over " + config.TildePath(c.over))
	}
	out[0] = pad(head, c.w-ansi.StringWidth(state)) + state
	out[1] = c.chrome.Faint.Wrap(strings.Repeat("─", c.w))

	fw, fh := c.formW(), c.formH()
	form := c.form(fw, fh)
	px, py, pw, ph := c.previewRect()
	prev := c.previewLines(pw, ph)
	for i := 2; i < c.h-2; i++ {
		line := ""
		if j := i - 2; j < len(form) {
			line = form[j]
		}
		if px > 0 { // side by side
			line = pad(line, fw) + theme.Reset + c.chrome.Pane.Rule
			if j := i - py; j >= 0 && j < len(prev) {
				line += prev[j]
			} else if i == py-1 {
				line += c.previewLabel(pw)
			}
		} else if j := i - py; j >= 0 && j < len(prev) {
			line = prev[j]
		} else if i == py-1 {
			line = c.previewLabel(pw)
		}
		out[i] = pad(line, c.w) + theme.Reset
	}
	if c.found != nil || len(c.orphans) > 0 {
		w := min(c.w, 74)
		prompt := c.recovery()
		prompt.WithWidth(w - 6)
		title := "Missing themes"
		if c.found != nil {
			title = "Restore changes to " + filepath.Base(c.found.Path) + "?"
		}
		box := c.preview.boxed(title, strings.Split(prompt.View(), "\n"), w)
		overlayOn(out[2:c.h-2], box, c.w)
	} else if c.confirm != nil {
		w := min(48, c.w)
		c.confirm.WithWidth(w - 6)
		box := c.preview.boxed("Save changes before quitting?", strings.Split(c.confirm.View(), "\n"), w)
		overlayOn(out[2:c.h-2], box, c.w)
	} else if c.choosing {
		body := out[2 : c.h-2]
		groups := c.chooseGroups
		groups[c.chooseG] = c.chooseFilter.names(groups[c.chooseG])
		centerLayer(body, c.preview.themeBox(groups, &c.chooseFilter, c.chooseSw, c.chooseG, c.chooseCur, "Based on", min(84, c.w), max(c.h-12, 3)), c.w)
	}
	out[c.h-2] = pad(c.footerMsg(), c.w)
	out[c.h-1] = pad(c.hints(), c.w)
	return strings.Join(out, "\n")
}

func (c *configModel) form(w, h int) []string {
	if c.field != nil {
		return strings.Split(c.field.View(), "\n")
	}
	if c.picker != nil {
		return c.picker.lines(w)
	}
	const labelW = 16
	var out []string
	for i := c.formViewport.YOffset(); i < len(c.rows) && len(out) < h; i++ {
		r := c.rows[i]
		if r.kind == rowSection {
			out = append(out, sectionHeading(" "+c.chrome.Pane.Label.Wrap(r.label), w))
			continue
		}
		val := c.value(r)
		switch {
		case r.kind == rowColor:
			shown := val
			if val == "" {
				shown = "terminal's own"
			}
			val = swatchOf(val, 2) + " " + shown
		case r.kind == rowKey && c.binding && i == c.cur:
			val = c.chrome.Accent.Wrap("press a key… (esc cancels, backspace resets)")
		case r.kind == rowChoice || r.kind == rowNumber:
			val = "◂ " + val + " ▸"
		}
		mark := " "
		if c.changed(r) {
			mark = c.chrome.Warning.Wrap("•")
		}
		text := "  " + pad(r.label, labelW) + mark + " " + val
		if i == c.cur {
			text = c.chrome.List.Rail + c.chrome.List.Cursor.Wrap(" "+pad(r.label, labelW)) + mark + " " + val
		}
		out = append(out, pad(text, w))
	}
	return out
}

func (c *configModel) footerMsg() string {
	if d := c.found; d != nil {
		return " " + c.chrome.Warning.Wrap("unsaved changes to "+config.TildePath(d.Path)+" from "+d.When.Format("Jan 2 15:04")) +
			c.chrome.Muted.Wrap(" · ") + c.chrome.Accent.Wrap("r") + c.chrome.Muted.Wrap(" restore · ") + c.chrome.Accent.Wrap("d") + c.chrome.Muted.Wrap(" discard")
	}
	if len(c.orphans) > 0 {
		names := make([]string, len(c.orphans))
		for i, o := range c.orphans {
			names[i] = o.String()
		}
		return " " + c.chrome.Warning.Wrap("missing themes: "+strings.Join(names, "; ")) + c.chrome.Muted.Wrap(" · ") + c.chrome.Accent.Wrap("y") +
			c.chrome.Muted.Wrap(" remove for good · ") + c.chrome.Accent.Wrap("n") + c.chrome.Muted.Wrap(" keep")
	}
	if c.confirm != nil {
		return " " + c.chrome.Muted.Wrap("s save · d discard · esc keep editing")
	}
	return " " + c.msg
}

func (c *configModel) hints() string {
	k := keys.Display
	var hints []key.Binding
	switch {
	case c.found != nil:
		hints = []key.Binding{k("r", "restore"), k("d", "discard")}
	case len(c.orphans) > 0:
		hints = []key.Binding{k("y", "remove"), k("n", "keep")}
	case c.confirm != nil:
		hints = []key.Binding{k("enter", "confirm"), k("esc", "cancel"), k("←/→", "choose")}
	case c.picker != nil:
		hints = []key.Binding{k("enter", "keep"), k("esc", "cancel"), k("↑/↓", "slider"), k("←/→", "change (shift ×10)"), k("ctrl+y", "copy hex"), k("click", "set")}
	case c.field != nil:
		hints = []key.Binding{k("enter", "keep"), k("esc", "cancel")}
		if _, ok := c.field.(*huh.Select[string]); ok {
			hints = append(hints, k("/", "filter"))
		}
	case c.compactPreview():
		hints = []key.Binding{k("p", "depth"), k("o", "overlay"), k("esc", "form")}
	case c.binding:
		hints = []key.Binding{k("esc", "cancel"), k("⌫", "reset")}
	case c.choosing:
		hints = []key.Binding{k("/", "filter"), k("enter", "keep"), k("esc", "cancel"), k("↑/↓", "preview"), k("←/→ tab", "group")}
	default:
		hints = []key.Binding{k("ctrl+s", "save"), k("esc", "quit"), k("enter", "edit"), k("↑/↓", "field"), k("←/→", "change"), k("⌫", "reset"), k("a", "all tokens"), k("p", "depth"), k("o", "overlay")}
	}
	if c.w < 100 && c.h < 24 && c.field == nil && c.picker == nil && !c.choosing && c.confirm == nil {
		hints = append([]key.Binding{k("v", "form/preview")}, hints...)
	}
	help := c.preview.help
	help.Styles = c.chrome.Help
	help.SetWidth(c.w - 1)
	return " " + help.ShortHelpView(hints)
}
