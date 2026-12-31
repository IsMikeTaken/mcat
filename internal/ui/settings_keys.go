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

// reservedKeys are taken by the terminal or by mcat itself before a binding could see them.
var reservedKeys = map[string]string{
	"ctrl+c": "always quits", "ctrl+z": "suspends the program", "ctrl+s": "is flow control in many terminals",
	"ctrl+q": "is flow control in many terminals",
}

func (c *configModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		c.w, c.h = msg.Width, msg.Height
		c.sizeField()
		c.revealField()
		_, _, w, h := c.previewRect()
		_, cmd = c.preview.Update(tea.WindowSizeMsg{Width: w, Height: h})
	case tea.ColorProfileMsg: // Preview depth is independently selectable.
		c.chrome = theme.NewStyles(c.s.Theme, false, msg.Profile > colorprofile.NoTTY && msg.Profile < colorprofile.ANSI256)
		return c, nil
	case tea.BackgroundColorMsg:
		r, g, b, _ := msg.RGBA()
		c.bg = fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
		_, cmd = c.preview.Update(msg)
	case tea.PasteMsg:
		cmd = c.paste(msg)
	case tea.KeyPressMsg:
		var quit bool
		if cmd, quit = c.key(msg); quit {
			return c, tea.Quit
		}
	case tea.MouseClickMsg:
		cmd = c.click(msg.Mouse())
	case tea.MouseMotionMsg:
		if m := msg.Mouse(); m.Button == tea.MouseLeft && c.picker != nil {
			cmd = c.click(m)
		}
	case tea.MouseWheelMsg:
		if c.compactPreview() || c.binding || c.picker != nil || c.asking() {
			return c, nil
		}
		d := 1
		if msg.Mouse().Button == tea.MouseWheelUp {
			d = -1
		}
		c.move(d)
	default: // the preview's own work: renders, loads, timers
		if c.field != nil {
			_, cmd = c.field.Update(msg)
		}
		_, work := c.preview.Update(msg)
		cmd = tea.Batch(cmd, work)
	}
	c.showcase()
	cmds := append([]tea.Cmd{cmd}, c.preview.cmds...)
	c.preview.cmds = nil
	c.keepDraft()
	return c, tea.Batch(cmds...)
}

// asking reports an open question, field or theme popup. These are driven by the keyboard only.
func (c *configModel) asking() bool {
	return c.found != nil || len(c.orphans) > 0 || c.field != nil || c.choosing || c.confirm != nil
}

// paste puts pasted text in the input that is open.
func (c *configModel) paste(msg tea.PasteMsg) tea.Cmd {
	switch {
	case c.choosing && c.chooseFilter.typing:
		c.chooseFilter.update(msg, c.chooseGroups[c.chooseG])
		c.chooseCur = 0
		return c.previewChoice()
	case c.field != nil:
		_, cmd := c.field.Update(msg)
		return cmd
	case c.picker != nil && c.picker.row == pickHex:
		c.picker.hex.Focus()
		c.picker.hex, _ = c.picker.hex.Update(msg)
		if v := c.picker.hex.Value(); theme.ColorValue.MatchString(v) {
			c.picker.set(v)
			c.setColor(c.rows[c.cur].id, v)
			return c.restyle()
		}
	}
	return nil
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

// key handles a key press; quit reports leaving the editor. An open question, popup or field gets the key
// first, then the form.
func (c *configModel) key(k tea.KeyPressMsg) (cmd tea.Cmd, quit bool) {
	s := k.String()
	switch {
	case s == "ctrl+c": // a draft of unsaved changes stays, offered next time
		return nil, true
	case c.found != nil:
		return c.draftKey(k), false
	case len(c.orphans) > 0:
		c.orphanKey(k)
		return nil, false
	case c.choosing:
		return c.chooserKey(k), false
	case c.confirm != nil:
		return c.confirmKey(k)
	case c.picker != nil:
		return c.pickerKey(k), false
	case c.binding:
		c.bindKey(s)
		return nil, false
	case c.field != nil:
		return c.fieldKey(k), false
	case c.compactPreview():
		switch s {
		case "esc":
			s = "v"
		case "v", "p", "o", "q":
		default:
			return nil, false
		}
	}
	return c.formKey(s)
}

// draftKey answers whether to restore the unsaved changes an earlier editor left behind.
func (c *configModel) draftKey(k tea.KeyPressMsg) tea.Cmd {
	switch decisionKey(c.recovery(), k, "r", "d") {
	case "r":
		if err := c.restore(c.found); err != nil {
			c.msg = c.chrome.Error.Wrap("✗ " + err.Error() + setAside(c.draft))
		} else {
			c.msg = c.chrome.Success.Wrap("✓ ") + "draft restored"
		}
		c.found, c.recoveryPrompt = nil, nil
		return c.restyle()
	case "d":
		c.found, c.recoveryPrompt = nil, nil
		c.dropDraft()
		c.msg = "draft discarded"
	}
	return nil
}

// orphanKey answers whether to remove the themes the config names that don't exist.
func (c *configModel) orphanKey(k tea.KeyPressMsg) {
	switch decisionKey(c.recovery(), k, "y", "n") {
	case "y":
		n, err := len(c.orphans), config.RemoveOrphans(c.orphans)
		c.orphans, c.recoveryPrompt = nil, nil
		if err != nil {
			c.msg = c.chrome.Error.Wrap("✗ " + err.Error())
			return
		}
		fresh, _ := config.Load(c.files...)
		fresh.HistoryFile, fresh.File = c.s.HistoryFile, c.s.File
		c.s = fresh
		c.msg = c.chrome.Success.Wrap("✓ ") + fmt.Sprintf("removed %d missing theme(s) from your config", n)
	case "n", "esc":
		c.orphans, c.recoveryPrompt = nil, nil
	}
}

// chooserKey drives the theme popup: its filter takes typed text, the rest moves through the themes.
func (c *configModel) chooserKey(k tea.KeyPressMsg) tea.Cmd {
	previous := c.chooseFilter.input.Value()
	if !c.chooseFilter.handle(k, c.chooseGroups[c.chooseG]) {
		return c.chooseKey(k.String())
	}
	if previous == c.chooseFilter.input.Value() {
		return nil
	}
	c.chooseCur = 0
	return c.previewChoice()
}

// confirmKey answers whether to save before leaving.
func (c *configModel) confirmKey(k tea.KeyPressMsg) (cmd tea.Cmd, quit bool) {
	s := k.String()
	if s == "enter" {
		s = "d"
		if c.confirm.GetValue().(bool) {
			s = "s"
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
		_, cmd = c.confirm.Update(k)
	}
	return cmd, false
}

// pickerKey drives the colour picker. The preview shows the colour while it is being picked.
func (c *configModel) pickerKey(k tea.KeyPressMsg) tea.Cmd {
	if k.String() == "ctrl+y" {
		hex := theme.ToHex(theme.RGBOf(c.picker.value()))
		c.msg = "copied " + hex
		return tea.SetClipboard(hex)
	}
	done, keep, cmd := c.picker.key(k)
	id, v := c.rows[c.cur].id, c.picker.value()
	if done && !keep {
		c.unsetIfSame(id, c.picker.old)
	} else {
		c.setColor(id, v)
	}
	if done {
		if keep {
			recent := append([]string{v}, slices.DeleteFunc(c.recent, func(x string) bool { return x == v })...)
			c.recent = recent[:min(len(recent), 8)]
		}
		c.picker = nil
	}
	return tea.Batch(cmd, c.restyle())
}

// bindKey binds the pressed key to the action under the cursor. Esc cancels, backspace resets it.
func (c *configModel) bindKey(s string) {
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
}

// fieldKey drives the open input or list. Enter keeps the value when it is valid, esc drops it.
func (c *configModel) fieldKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		c.field = nil
		return nil
	case "enter":
	default:
		_, cmd := c.field.Update(k)
		return cmd
	}
	if sel, ok := c.field.(*huh.Select[string]); ok {
		filtering := sel.GetFiltering()
		if _, cmd := sel.Update(k); filtering {
			return cmd
		}
	}
	v := c.field.GetValue().(string)
	if err := c.validateField(v); err != nil {
		c.msg = c.chrome.Error.Wrap(err.Error())
		return nil
	}
	c.keepField(v)
	c.field = nil
	c.msg = ""
	return c.restyle()
}

// keepField puts a field's value in the draft.
func (c *configModel) keepField(v string) {
	switch c.fieldID {
	case "name":
		c.name = v
	case "markdown":
		c.markdown = v
	case "code":
		c.code = v
	case "sidebar":
		c.sidebar, _ = strconv.Atoi(v) // validateField has checked both numbers
	case "maxw":
		c.maxW, _ = strconv.Atoi(v)
	case "focus":
		c.focus = v
	case "remember":
		c.remember = v
	case "popup":
		c.popup = v
	}
}

// formKey handles a key in the form itself.
func (c *configModel) formKey(s string) (cmd tea.Cmd, quit bool) {
	c.msg = ""
	switch s {
	case "esc", "q":
		if len(c.changes()) == 0 {
			return nil, true
		}
		c.confirm = decision("Save", "Discard", true, c.chrome)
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
		return c.togglePreview(), false
	case "p":
		c.depth = (c.depth + 1) % len(previewDepths)
		_, cmd = c.preview.Update(tea.ColorProfileMsg{Profile: previewDepths[c.depth].prof})
	case "o":
		c.over2 = (c.over2 + 1) % 3
	case "a":
		c.advanced = !c.advanced
		c.buildRows()
	case "left", "h":
		return c.stepBy(-1), false
	case "right", "l":
		return c.stepBy(1), false
	case "shift+left":
		return c.stepBy(-10), false
	case "shift+right":
		return c.stepBy(10), false
	case "backspace", "delete":
		return c.reset(c.rows[c.cur].id), false
	case "enter", "space":
		return c.editRow(c.rows[c.cur]), false
	}
	return cmd, false
}

// stepBy moves the setting under the cursor by d.
func (c *configModel) stepBy(d int) tea.Cmd {
	c.step(d)
	return c.restyle()
}

// reset takes a colour, a token or a key back to what is saved.
func (c *configModel) reset(id string) tea.Cmd {
	switch kind, name, _ := strings.Cut(id, ":"); kind {
	case "color":
		delete(c.colors, name)
	case "token":
		delete(c.tokens, name)
	case "key":
		delete(c.keys, name)
	}
	return c.restyle()
}

// togglePreview switches between the form and the preview on a terminal too small for both.
func (c *configModel) togglePreview() tea.Cmd {
	if c.w >= 100 || c.h >= 24 {
		return nil
	}
	c.previewOnly = !c.previewOnly
	_, _, w, h := c.previewRect()
	_, cmd := c.preview.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return cmd
}

// editRow opens what changes a row: an input, a list, the colour picker or the theme popup.
func (c *configModel) editRow(r row) tea.Cmd {
	switch {
	case r.kind == rowColor:
		c.picker = c.pickerFor(r)
	case r.kind == rowKey:
		c.binding = true
	case r.id == "from":
		c.openChooser()
	case r.kind == rowName, r.kind == rowNumber, len(c.choices(r.id)) > 0:
		return c.startField(r)
	default:
		return c.stepBy(1)
	}
	return nil
}

func (c *configModel) validateField(v string) error {
	switch c.fieldID {
	case "name":
		if len(v) > 32 || !themeName.MatchString(v) {
			return errors.New("use 1–32 lowercase letters, digits, hyphens or underscores, and start with a letter or digit")
		}
	case "sidebar", "maxw":
		n, err := strconv.Atoi(v)
		if c.fieldID == "sidebar" && (err != nil || n < 16 || n > 80) {
			return errors.New("the sidebar width must be 16–80")
		}
		if c.fieldID == "maxw" && (err != nil || n != 0 && (n < 40 || n > 400)) {
			return errors.New("the reading width must be 0 or 40–400")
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
		choices := c.choices(r.id)
		opts := make([]huh.Option[string], 0, len(choices))
		for _, v := range choices {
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

// click selects a form row, or sets a slider when the picker is open.
func (c *configModel) click(m tea.Mouse) tea.Cmd {
	if c.compactPreview() {
		return nil
	}
	if c.asking() {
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
