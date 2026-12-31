package ui

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/theme"
)

// reservedKeys are taken by the terminal or by mark itself before a binding could see them.
var reservedKeys = map[string]string{
	"ctrl+c": "always quits", "ctrl+z": "suspends the program", "ctrl+s": "is flow control in many terminals",
	"ctrl+q": "is flow control in many terminals",
}

func (c *configModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		c.w, c.h = msg.Width, msg.Height
		c.sizeField()
		c.revealField()
		_, _, pw, ph := c.previewRect()
		_, cmd := c.preview.Update(tea.WindowSizeMsg{Width: pw, Height: ph})
		cmds = append(cmds, cmd)
	case tea.ColorProfileMsg: // Preview depth is independently selectable.
		c.chrome = theme.NewStyles(c.s.Theme, false, msg.Profile > colorprofile.NoTTY && msg.Profile < colorprofile.ANSI256)
		return c, nil
	case tea.BackgroundColorMsg:
		r, g, b, _ := msg.RGBA()
		c.bg = fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
		_, cmd := c.preview.Update(msg)
		cmds = append(cmds, cmd)
	case tea.PasteMsg:
		switch {
		case c.choosing && c.chooseFilter.typing:
			c.chooseFilter.update(msg, c.chooseGroups[c.chooseG])
			c.chooseCur = 0
			cmds = append(cmds, c.previewChoice())
		case c.field != nil:
			_, cmd := c.field.Update(msg)
			cmds = append(cmds, cmd)
		case c.picker != nil && c.picker.row == pickHex:
			c.picker.hex.Focus()
			c.picker.hex, _ = c.picker.hex.Update(msg)
			if v := c.picker.hex.Value(); theme.ColorValue.MatchString(v) {
				c.picker.set(v)
				c.setColor(c.rows[c.cur].id, v)
				cmds = append(cmds, c.restyle())
			}
		}
	case tea.KeyPressMsg:
		cmd, quit := c.key(msg)
		if quit {
			return c, tea.Quit
		}
		cmds = append(cmds, cmd)
	case tea.MouseClickMsg:
		cmds = append(cmds, c.click(msg.Mouse()))
	case tea.MouseMotionMsg:
		if m := msg.Mouse(); m.Button == tea.MouseLeft && c.picker != nil {
			cmds = append(cmds, c.click(m))
		}
	case tea.MouseWheelMsg:
		if c.compactPreview() || c.found != nil || len(c.orphans) > 0 || c.binding || c.field != nil || c.choosing || c.picker != nil || c.confirm != nil {
			return c, nil
		}
		if m := msg.Mouse(); m.Button == tea.MouseWheelUp {
			c.move(-1)
		} else {
			c.move(1)
		}
	default: // the preview's own work: renders, loads, timers
		if c.field != nil {
			_, cmd := c.field.Update(msg)
			cmds = append(cmds, cmd)
		}
		_, cmd := c.preview.Update(msg)
		cmds = append(cmds, cmd)
	}
	c.showcase()
	cmds = append(cmds, c.preview.cmds...)
	c.preview.cmds = nil
	c.keepDraft()
	return c, tea.Batch(cmds...)
}

func (c *configModel) move(d int) {
	step := 1
	if d < 0 {
		step = -1
	}
	for i := min(max(c.cur+d, 1), len(c.rows)-1); i >= 1 && i < len(c.rows); i += step {
		if c.rows[i].kind != rowSection {
			c.cur = i
			break
		}
	}
	c.revealField()
}

// key handles a key press; quit reports leaving the editor.
func (c *configModel) key(k tea.KeyPressMsg) (cmd tea.Cmd, quit bool) {
	s := k.String()
	if s == "ctrl+c" { // a draft of unsaved changes stays, offered next time
		return nil, true
	}
	switch {
	case c.found != nil:
		switch decisionKey(c.recovery(), k, "r", "d") {
		case "r":
			if err := c.restore(c.found); err != nil {
				c.msg = c.chrome.Error.Wrap("✗ " + err.Error() + setAside(c.draft))
			} else {
				c.msg = c.chrome.Success.Wrap("✓ ") + "draft restored"
			}
			c.found = nil
			c.recoveryPrompt = nil
			return c.restyle(), false
		case "d":
			c.found = nil
			c.recoveryPrompt = nil
			c.dropDraft()
			c.msg = "draft discarded"
		}
		return nil, false
	case len(c.orphans) > 0:
		switch decisionKey(c.recovery(), k, "y", "n") {
		case "y":
			n, err := len(c.orphans), config.RemoveOrphans(c.orphans)
			c.orphans = nil
			c.recoveryPrompt = nil
			if err != nil {
				c.msg = c.chrome.Error.Wrap("✗ " + err.Error())
				return nil, false
			}
			fresh, _ := config.Load(c.files...)
			fresh.HistoryFile, fresh.File = c.s.HistoryFile, c.s.File
			c.s = fresh
			c.msg = c.chrome.Success.Wrap("✓ ") + fmt.Sprintf("removed %d missing theme(s) from your config", n)
		case "n", "esc":
			c.orphans = nil
			c.recoveryPrompt = nil
		}
		return nil, false
	case c.choosing:
		previous := c.chooseFilter.input.Value()
		if c.chooseFilter.handle(k, c.chooseGroups[c.chooseG]) {
			if previous == c.chooseFilter.input.Value() {
				return nil, false
			}
			c.chooseCur = 0
			return c.previewChoice(), false
		}
		return c.chooseKey(s), false
	case c.confirm != nil:
		if s == "enter" {
			if c.confirm.GetValue().(bool) {
				s = "s"
			} else {
				s = "d"
			}
		}
		switch s {
		case "s", "y":
			if err := c.save(); err != nil {
				c.confirm, c.msg = nil, c.chrome.Error.Wrap("✗ "+err.Error())
				return nil, false
			}
			return nil, true
		case "d", "n":
			c.dropDraft()
			return nil, true
		case "esc":
			c.confirm = nil
		default:
			_, cmd := c.confirm.Update(k)
			return cmd, false
		}
		return nil, false
	case c.picker != nil:
		if s == "ctrl+y" {
			hex := theme.ToHex(theme.RGBOf(c.picker.value()))
			c.msg = "copied " + hex
			return tea.SetClipboard(hex), false
		}
		done, keep, cmd := c.picker.key(k)
		id := c.rows[c.cur].id
		if done {
			if keep {
				v := c.picker.value()
				c.setColor(id, v)
				recent := append([]string{v}, slices.DeleteFunc(c.recent, func(x string) bool { return x == v })...)
				c.recent = recent[:min(len(recent), 8)]
			} else {
				c.unsetIfSame(id, c.picker.old)
			}
			c.picker = nil
		} else {
			c.setColor(id, c.picker.value()) // live in the preview while picking
		}
		return tea.Batch(cmd, c.restyle()), false
	case c.binding:
		c.binding = false
		action := strings.TrimPrefix(c.rows[c.cur].id, "key:")
		switch why, reserved := reservedKeys[s]; {
		case s == "esc":
		case s == "backspace":
			delete(c.keys, action)
		case reserved:
			c.msg = c.chrome.Warning.Wrap("! " + s + " can't be bound: it " + why)
		default:
			c.keys[action] = []string{s}
			if other := c.boundTo(s, action); other != "" {
				c.msg = c.chrome.Warning.Wrap("! " + s + " is also bound to " + other)
			}
		}
		return nil, false
	case c.field != nil:
		switch s {
		case "esc":
			c.field = nil
		case "enter":
			if sel, ok := c.field.(*huh.Select[string]); ok {
				filtering := sel.GetFiltering()
				_, cmd := sel.Update(k)
				if filtering {
					return cmd, false
				}
			}
			v := c.field.GetValue().(string)
			if err := c.validateField(v); err != nil {
				c.msg = c.chrome.Error.Wrap(err.Error())
				return nil, false
			}
			switch c.fieldID {
			case "name":
				c.name = v
			case "markdown":
				c.markdown = v
			case "code":
				c.code = v
			case "sidebar":
				c.sidebar, _ = strconv.Atoi(v)
			case "maxw":
				c.maxW, _ = strconv.Atoi(v)
			case "focus":
				c.focus = v
			case "remember":
				c.remember = v
			case "popup":
				c.popup = v
			}
			c.field = nil
			c.msg = ""
			return c.restyle(), false
		default:
			_, cmd := c.field.Update(k)
			return cmd, false
		}
		return nil, false
	}

	if c.compactPreview() {
		switch s {
		case "esc":
			s = "v"
		case "v", "p", "o", "q":
		default:
			return nil, false
		}
	}
	c.msg = ""
	r := c.rows[c.cur]
	switch s {
	case "esc", "q":
		if len(c.changes()) > 0 {
			c.confirm = decision("Save", "Discard", true, c.chrome)
			return nil, false
		}
		return nil, true
	case "ctrl+s":
		if err := c.save(); err != nil {
			c.msg = c.chrome.Error.Wrap("✗ " + err.Error())
		}
		return c.restyle(), false
	case "up", "k":
		c.move(-1)
	case "down", "j":
		c.move(1)
	case "pgup":
		c.move(-c.formH())
	case "pgdown":
		c.move(c.formH())
	case "v":
		if c.w < 100 && c.h < 24 {
			c.previewOnly = !c.previewOnly
			_, _, w, h := c.previewRect()
			_, cmd := c.preview.Update(tea.WindowSizeMsg{Width: w, Height: h})
			return cmd, false
		}
	case "p":
		c.depth = (c.depth + 1) % len(previewDepths)
		_, cmd := c.preview.Update(tea.ColorProfileMsg{Profile: previewDepths[c.depth].prof})
		return cmd, false
	case "o":
		c.over2 = (c.over2 + 1) % 3
	case "a":
		c.advanced = !c.advanced
		c.buildRows()
	case "left", "h", "shift+left", "right", "l", "shift+right":
		d := 1
		if strings.HasSuffix(s, "left") || s == "h" {
			d = -1
		}
		if strings.HasPrefix(s, "shift+") {
			d *= 10
		}
		c.step(d)
		return c.restyle(), false
	case "backspace", "delete": // back to what's saved
		switch {
		case strings.HasPrefix(r.id, "color:"):
			delete(c.colors, strings.TrimPrefix(r.id, "color:"))
		case strings.HasPrefix(r.id, "token:"):
			delete(c.tokens, strings.TrimPrefix(r.id, "token:"))
		case strings.HasPrefix(r.id, "key:"):
			delete(c.keys, strings.TrimPrefix(r.id, "key:"))
		}
		return c.restyle(), false
	case "enter", "space":
		switch r.kind {
		case rowName, rowNumber:
			return c.startField(r), false
		case rowColor:
			c.picker = c.pickerFor(r)
		case rowKey:
			c.binding = true
		case rowChoice:
			if r.id == "from" {
				c.openChooser()
				return nil, false
			}
			if len(c.choices(r.id)) > 0 {
				return c.startField(r), false
			}
			c.step(1)
			return c.restyle(), false
		default:
			c.step(1)
			return c.restyle(), false
		}
	}
	return nil, false
}

func (c *configModel) validateField(v string) error {
	switch c.fieldID {
	case "name":
		if len(v) > 32 || !themeName.MatchString(v) {
			return errors.New("Use 1–32 lowercase letters, digits, hyphens or underscores; start with a letter or digit.")
		}
	case "sidebar", "maxw":
		n, err := strconv.Atoi(v)
		if c.fieldID == "sidebar" && (err != nil || n < 16 || n > 80) {
			return errors.New("Sidebar width must be 16–80.")
		}
		if c.fieldID == "maxw" && (err != nil || n != 0 && (n < 40 || n > 400)) {
			return errors.New("Reading width must be 0 or 40–400.")
		}
	}
	return nil
}

func (c *configModel) startField(r row) tea.Cmd {
	c.fieldID = r.id
	value := c.value(r)
	switch r.kind {
	case rowChoice:
		switch r.id {
		case "markdown":
			value = c.markdown
		case "code":
			value = c.code
		case "popup":
			value = c.popup
		case "remember":
			value = c.remember
		case "focus":
			value = c.focus
		}
		var opts []huh.Option[string]
		for _, v := range c.choices(r.id) {
			label := v
			if label == "" {
				label = "Theme default"
			}
			opts = append(opts, huh.NewOption(label, v))
		}
		c.field = huh.NewSelect[string]().Title(r.label).Options(opts...).Value(&value)
	default:
		if r.id == "maxw" {
			value = strconv.Itoa(c.maxW)
		}
		if r.id == "sidebar" {
			value = strconv.Itoa(c.sidebar)
		}
		c.field = huh.NewInput().Title(r.label).Value(&value).Validate(c.validateField)
	}
	c.field.WithTheme(huh.ThemeFunc(func(bool) *huh.Styles {
		t := huh.ThemeBase16(!c.s.Theme.IsLight())
		t.Focused.Title = c.chrome.Grid.Header.BorderBottom(false)
		return t
	}))
	c.field.WithKeyMap(huh.NewDefaultKeyMap())
	c.sizeField()
	return tea.Batch(c.field.Init(), c.field.Focus())
}

func (c *configModel) sizeField() {
	if c.field != nil {
		c.field.WithWidth(max(10, c.formW()-2))
		c.field.WithHeight(max(3, c.formH()-2))
	}
}

// boundTo is another action that already has key s, if any.
func (c *configModel) boundTo(s, except string) string {
	for _, n := range slices.Sorted(maps.Keys(c.s.Keys.Actions())) {
		if n != except && slices.Contains(c.keysOf(n), s) {
			return strings.ReplaceAll(n, "_", " ")
		}
	}
	return ""
}

func (c *configModel) click(m tea.Mouse) tea.Cmd {
	if c.compactPreview() {
		return nil
	}
	if c.found != nil || c.field != nil || c.choosing || c.confirm != nil || len(c.orphans) > 0 { // keyboard driven
		return nil
	}
	if c.picker != nil {
		c.picker.click(m.Y-2-2, m.X-barX)
		c.setColor(c.rows[c.cur].id, c.picker.value())
		return c.restyle()
	}
	if m.X < c.formW() && m.Y >= 2 && m.Y < 2+c.formH() {
		if i := c.formViewport.YOffset() + m.Y - 2; i < len(c.rows) && c.rows[i].kind != rowSection {
			c.cur = i
		}
	}
	return nil
}
