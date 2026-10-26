package main

import (
	"bytes"
	"embed"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	glamourstyles "charm.land/glamour/v2/styles"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"mark2/internal/config"
	"mark2/internal/history"
	"mark2/internal/theme"
)

// mark2 --config: a form for the settings and a theme, beside the real mark2 drawing a sample document
// in that theme as it changes. Saving writes only what changed, into the file being edited, through
// setConfig, so the rest of the file and its comments stay.

//go:embed sample
var sampleFS embed.FS

type rowKind int

const (
	rowSection rowKind = iota
	rowName
	rowChoice
	rowNumber
	rowColor
	rowKey
)

type row struct {
	kind  rowKind
	id    string // "from", "color:accent", "token:syntax.keyword", "key:quit", …
	label string
}

// previewDepths are what the preview can show the theme as: the colours of other terminals.
var previewDepths = []struct {
	name string
	prof colorprofile.Profile
}{{"truecolor", colorprofile.TrueColor}, {"256 colours", colorprofile.ANSI256}, {"16 colours", colorprofile.ANSI}, {"no colour", colorprofile.ASCII}}

// reservedKeys are taken by the terminal or by mark itself before a binding could see them.
var reservedKeys = map[string]string{
	"ctrl+c": "always quits", "ctrl+z": "suspends the program", "ctrl+s": "is flow control in many terminals",
	"ctrl+q": "is flow control in many terminals",
}

var themeName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

type configModel struct {
	path, over string          // the file being edited, and the one it is read over ("" for none)
	files      []string        // what is read, global then local, whether or not they exist yet
	s          config.Settings // as saved

	// the draft: a theme called name, a copy of from with these changes, plus layout and keys
	name, from, markdown, code string
	colors, tokens             map[string]string // changed palette colours, changed tokens
	keys                       map[string][]string
	sidebar, maxW              int
	focus, popup, remember     string // popup, remember: "on" or "off"
	use, advanced              bool

	rows              []row
	cur, top          int
	w, h              int
	editing           bool // typing the theme's name
	nameIn            textinput.Model
	picker            *colorPicker
	binding           bool // waiting for a key to bind
	confirm           bool // quitting with unsaved changes
	msg               string
	recent            []string
	bg                string // the terminal's background, for contrast
	preview           *model
	sampleDir         string
	draft             string          // the draft file kept while there are unsaved changes; "" for none
	drafted           []byte          // what was last written to it
	found             *draftFile      // a draft left by an editor closed with unsaved changes, until answered
	gen, depth, over2 int             // draft generation (a fresh preview theme name each change), preview depth, preview overlay
	orphans           []config.Orphan // missing themes the config names, until answered

	// the theme popup (enter on "based on"): the groups shown, the cursor, and what to go back to on esc
	choosing           bool
	chooseG, chooseCur int
	chooseGroups       [3][]string
	chooseSw           map[string]string
	chooseOld          [3]string // from, markdown, code
}

func newConfigModel(path string, files []string, s config.Settings) *configModel {
	c := &configModel{path: path, files: files, s: s, colors: map[string]string{}, tokens: map[string]string{}, keys: map[string][]string{}, use: true}
	for _, f := range files {
		if _, err := os.Stat(f); err == nil && f != path && f == files[0] {
			c.over = f // editing the local file over an existing global one
		}
	}
	c.from, c.name = s.ThemeName, "my-"+s.ThemeName
	if _, builtIn := theme.Builtin[s.ThemeName]; !builtIn {
		c.name = s.ThemeName // a theme of yours: edited in place
	}
	base := s.Themes[c.from]
	c.markdown, c.code = base.Markdown, base.Code
	c.advanced = base.Tokens != nil // a designed theme is changed through its tokens, keeping the rest of its design
	c.sidebar, c.maxW, c.focus = s.SidebarWidth, s.MaxWidth, s.Focus
	if c.focus == "" {
		c.focus = "files"
	}
	c.popup = map[bool]string{true: "on", false: "off"}[s.CopyPopup]
	c.remember = map[bool]string{true: "on", false: "off"}[s.Remember]
	c.orphans = s.Orphans
	c.nameIn = textinput.New()
	c.nameIn.Prompt, c.nameIn.CharLimit = "", 32
	c.buildRows()
	return c
}

// theme is the draft theme: from's theme with the changes laid over it, the way resolveTheme does.
func (c *configModel) theme() theme.Theme {
	t := c.s.Themes[c.from]
	t.Markdown, t.Code = c.markdown, c.code
	if len(c.colors) > 0 {
		p := t.Palette
		for n, v := range c.colors {
			*p.Fields()[n] = v
		}
		t.Palette, t.Tokens = p, nil
	}
	if len(c.tokens) > 0 {
		k := t.Resolved()
		for _, f := range k.Fields() {
			if v, ok := c.tokens[f.Name]; ok {
				*f.Ptr = v
			}
		}
		t.Tokens = &k
	}
	return t
}

var paletteNames = []string{"text", "muted", "accent", "border_active", "border_inactive", "selection", "match", "code_border", "warning"}

func (c *configModel) buildRows() {
	c.rows = []row{
		{rowSection, "", "theme"},
		{rowName, "name", "name"},
		{rowChoice, "from", "based on"},
		{rowChoice, "markdown", "markdown"},
		{rowChoice, "code", "code"},
		{rowChoice, "use", "use it"},
		{rowSection, "", "colours"},
		{rowChoice, "mode", "show"},
	}
	if c.advanced {
		k := c.theme().Resolved()
		for _, f := range k.Fields() {
			c.rows = append(c.rows, row{rowColor, "token:" + f.Name, strings.ReplaceAll(f.Name, "_", " ")})
		}
	} else {
		for _, n := range paletteNames {
			c.rows = append(c.rows, row{rowColor, "color:" + n, strings.ReplaceAll(n, "_", " ")})
		}
	}
	c.rows = append(c.rows,
		row{rowSection, "", "layout"},
		row{rowNumber, "sidebar", "sidebar width"},
		row{rowNumber, "maxw", "max width"},
		row{rowChoice, "focus", "start in"},
		row{rowChoice, "popup", "copy popup"},
		row{rowSection, "", "history"},
		row{rowChoice, "remember", "remember place"},
		row{rowSection, "", "keys"},
	)
	acts := c.s.Keys.Actions()
	for _, n := range slices.Sorted(maps.Keys(acts)) {
		c.rows = append(c.rows, row{rowKey, "key:" + n, strings.ReplaceAll(n, "_", " ")})
	}
	c.cur = min(max(c.cur, 1), len(c.rows)-1)
	for c.rows[c.cur].kind == rowSection {
		c.cur++
	}
}

// value shows a row's setting.
func (c *configModel) value(r row) string {
	t := c.theme()
	switch {
	case r.id == "name":
		return c.name
	case r.id == "from":
		return c.from
	case r.id == "markdown":
		return orGenerated(c.markdown)
	case r.id == "code":
		return orGenerated(c.code)
	case r.id == "use":
		return yesNo(c.use, "as theme.name", "no, only save it")
	case r.id == "mode":
		if !c.advanced && c.s.Themes[c.from].Tokens != nil {
			return "the 9 palette colours (replaces " + c.from + "'s design)"
		}
		return yesNo(c.advanced, "all design tokens (mark2)", "the 9 palette colours")
	case r.id == "sidebar":
		return fmt.Sprint(c.sidebar)
	case r.id == "maxw":
		if c.maxW == 0 {
			return "no limit"
		}
		return fmt.Sprint(c.maxW)
	case r.id == "focus":
		return c.focus
	case r.id == "popup":
		return c.popup
	case r.id == "remember":
		return c.remember
	case strings.HasPrefix(r.id, "color:"):
		return *t.Palette.Fields()[strings.TrimPrefix(r.id, "color:")]
	case strings.HasPrefix(r.id, "token:"):
		k := t.Resolved()
		for _, f := range k.Fields() {
			if "token:"+f.Name == r.id {
				return *f.Ptr
			}
		}
	case strings.HasPrefix(r.id, "key:"):
		return strings.Join(c.keysOf(strings.TrimPrefix(r.id, "key:")), " ")
	}
	return ""
}

func (c *configModel) keysOf(action string) []string {
	if k, ok := c.keys[action]; ok {
		return k
	}
	return c.s.Keys.Actions()[action].Keys()
}

func orGenerated(s string) string {
	if s == "" {
		return "generated from the colours"
	}
	return s
}

func yesNo(b bool, yes, no string) string {
	if b {
		return yes
	}
	return no
}

// changed reports whether a row differs from what's saved.
func (c *configModel) changed(r row) bool {
	base := c.s.Themes[c.from]
	switch {
	case r.id == "name", r.id == "from":
		return c.name != c.from && c.themed()
	case r.id == "markdown":
		return c.markdown != base.Markdown
	case r.id == "code":
		return c.code != base.Code
	case r.id == "sidebar":
		return c.sidebar != c.s.SidebarWidth
	case r.id == "maxw":
		return c.maxW != c.s.MaxWidth
	case r.id == "focus":
		return c.focus != c.s.Focus && !(c.s.Focus == "" && c.focus == "files")
	case r.id == "popup":
		return (c.popup == "on") != c.s.CopyPopup
	case r.id == "remember":
		return (c.remember == "on") != c.s.Remember
	case strings.HasPrefix(r.id, "color:"):
		_, ok := c.colors[strings.TrimPrefix(r.id, "color:")]
		return ok
	case strings.HasPrefix(r.id, "token:"):
		_, ok := c.tokens[strings.TrimPrefix(r.id, "token:")]
		return ok
	case strings.HasPrefix(r.id, "key:"):
		_, ok := c.keys[strings.TrimPrefix(r.id, "key:")]
		return ok
	}
	return false
}

type change struct {
	keys  []string
	value any
}

// changes is what saving writes: only settings that differ from the file as read.
func (c *configModel) changes() []change {
	var out []change
	base := c.s.Themes[c.from]
	th := func(keys ...string) []string { return append([]string{"themes", c.name}, keys...) }
	themed := c.themed()
	if themed && c.name != c.from {
		out = append(out, change{th("from"), c.from})
	}
	if c.markdown != base.Markdown {
		out = append(out, change{th("markdown"), orKeyword(c.markdown)})
	}
	if c.code != base.Code {
		out = append(out, change{th("code"), orKeyword(c.code)})
	}
	for _, n := range slices.Sorted(maps.Keys(c.colors)) {
		out = append(out, change{th("colors", n), c.colors[n]})
	}
	for _, n := range slices.Sorted(maps.Keys(c.tokens)) {
		out = append(out, change{th(append([]string{"tokens"}, strings.Split(n, ".")...)...), c.tokens[n]})
	}
	name := c.from
	if themed {
		name = c.name
	}
	if c.use && name != c.s.ThemeName {
		out = append(out, change{[]string{"theme", "name"}, name})
	}
	if c.sidebar != c.s.SidebarWidth {
		out = append(out, change{[]string{"layout", "sidebar_width"}, c.sidebar})
	}
	if c.maxW != c.s.MaxWidth {
		out = append(out, change{[]string{"layout", "max_width"}, c.maxW})
	}
	if c.focus != c.s.Focus && !(c.s.Focus == "" && c.focus == "files") {
		out = append(out, change{[]string{"layout", "focus"}, c.focus})
	}
	if (c.popup == "on") != c.s.CopyPopup {
		out = append(out, change{[]string{"layout", "copy_popup"}, c.popup == "on"})
	}
	if (c.remember == "on") != c.s.Remember {
		out = append(out, change{[]string{"history", "remember"}, c.remember == "on"})
	}
	for _, n := range slices.Sorted(maps.Keys(c.keys)) {
		out = append(out, change{[]string{"keys", n}, c.keys[n]})
	}
	return out
}

// themed reports changes to the theme itself, which are saved as a theme of the draft's name.
func (c *configModel) themed() bool {
	base := c.s.Themes[c.from]
	return c.markdown != base.Markdown || c.code != base.Code || len(c.colors) > 0 || len(c.tokens) > 0
}

func orKeyword(style string) string {
	if style == "" {
		return config.Generated
	}
	return style
}

// save writes the changes, then reads the files again so the form starts over from what is saved.
func (c *configModel) save() error {
	if !themeName.MatchString(c.name) {
		return fmt.Errorf("name %q: use lowercase letters, digits, - and _", c.name)
	}
	ch := c.changes()
	if _, builtIn := theme.Builtin[c.name]; builtIn && slices.ContainsFunc(ch, func(x change) bool { return x.keys[0] == "themes" }) {
		return fmt.Errorf("%s is built in and can't be changed: give your theme another name", c.name)
	}
	var wrote []string
	for _, x := range ch {
		path, keys := c.path, x.keys
		if keys[0] == "themes" { // your themes are files of their own, in the themes folder
			if config.ThemesDir(c.files) == "" {
				return fmt.Errorf("no themes folder to save %s in", c.name)
			}
			path, keys = filepath.Join(config.ThemesDir(c.files), keys[1]+".yaml"), keys[2:]
		}
		if err := config.Set(path, keys, x.value); err != nil {
			return err
		}
		if !slices.Contains(wrote, config.TildePath(path)) {
			wrote = append(wrote, config.TildePath(path))
		}
	}
	s, warnings := config.Load(c.files...)
	s.HistoryFile = c.s.HistoryFile
	if !s.Remember && s.HistoryFile != "" { // opted out: the history goes at once
		if _, err := history.Forget(s.HistoryFile); err != nil {
			return fmt.Errorf("saved, but couldn't remove %s: %v", config.TildePath(s.HistoryFile), err)
		}
	}
	if len(warnings) > 0 {
		return fmt.Errorf("saved, but the config now warns: %s", strings.Join(warnings, "; "))
	}
	if slices.ContainsFunc(ch, func(x change) bool { return x.keys[0] == "themes" }) {
		c.from = c.name // the saved theme is now the one being edited, in place
	}
	c.s, c.colors, c.tokens, c.keys = s, map[string]string{}, map[string]string{}, map[string][]string{}
	base := s.Themes[c.from]
	c.markdown, c.code = base.Markdown, base.Code
	c.msg = styles.Success.Wrap("✓ ") + fmt.Sprintf("saved %d setting(s) to %s", len(ch), strings.Join(wrote, " and "))
	return nil
}

// choices lists what a choice row cycles through.
func (c *configModel) choices(id string) []string {
	switch id {
	case "from":
		var out []string
		for _, n := range config.ThemeNames(c.s.Themes) {
			if n != c.name || n == c.from { // a theme can't copy itself
				out = append(out, n)
			}
		}
		return out
	case "markdown":
		return append([]string{""}, slices.Sorted(maps.Keys(glamourstyles.DefaultStyles))...)
	case "code":
		return append([]string{""}, chromastyles.Names()...)
	case "focus":
		return []string{"files", "contents", "document"}
	case "popup", "remember":
		return []string{"on", "off"}
	}
	return nil
}

// step changes the row under the cursor by d: the next choice, or a number up or down.
func (c *configModel) step(d int) {
	r := c.rows[c.cur]
	switch r.id {
	case "use":
		c.use = !c.use
	case "mode":
		c.advanced = !c.advanced
		c.buildRows()
	case "sidebar":
		c.sidebar = max(min(c.sidebar+d, 80), 16)
	case "maxw":
		switch w := c.maxW + d; {
		case c.maxW == 0 && d > 0:
			c.maxW = 40
		case w < 40:
			c.maxW = 0
		default:
			c.maxW = min(w, 400)
		}
	default:
		list := c.choices(r.id)
		if len(list) == 0 {
			return
		}
		cur := map[string]*string{"from": &c.from, "markdown": &c.markdown, "code": &c.code, "focus": &c.focus, "popup": &c.popup, "remember": &c.remember}[r.id]
		i := (slices.Index(list, *cur) + sign(d) + len(list)) % len(list)
		if r.id == "from" {
			c.setFrom(list[i])
		} else {
			*cur = list[i]
		}
	}
}

// setFrom bases the draft on theme name, which brings its own markdown and code styles.
func (c *configModel) setFrom(name string) {
	c.from = name
	base := c.s.Themes[name]
	c.markdown, c.code = base.Markdown, base.Code
	if c.advanced {
		c.buildRows()
	}
}

// openChooser opens the theme popup on the theme the draft is based on, in its group.
func (c *configModel) openChooser() {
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
	list := c.chooseGroups[c.chooseG]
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
		c.chooseCur = max(slices.Index(c.chooseGroups[c.chooseG], c.from), 0)
	case "enter", "space":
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
	if list := c.chooseGroups[c.chooseG]; len(list) > 0 && list[c.chooseCur] != c.from {
		c.setFrom(list[c.chooseCur])
	}
	return c.restyle()
}

func sign(d int) int {
	if d < 0 {
		return -1
	}
	return 1
}

// pickerFor opens the colour picker on a colour row.
func (c *configModel) pickerFor(r row) *colorPicker {
	t := c.theme()
	k := t.Resolved()
	name := strings.TrimPrefix(strings.TrimPrefix(r.id, "color:"), "token:")
	// backgrounds are read against the text on them; everything else against the terminal's background
	against, of := c.bg, "the background"
	if strings.Contains(name, "bg") || strings.Contains(name, "selection") || name == "match" || name == "surface" || name == "border_inactive" {
		against, of = k.Text, "text"
		if against == "" {
			against = "#ffffff"
		}
	}
	var swatches []string
	for _, v := range []string{k.Text, k.TextMuted, k.Accent, k.Accent2, k.Accent3, k.SelBg, k.MatchActive, k.Error} {
		if v != "" && !slices.Contains(swatches, v) {
			swatches = append(swatches, v)
		}
	}
	swatches = append(append(swatches, ansi16...), c.recent...)
	return newColorPicker(r.label, c.value(r), k.Accent, swatches, against, of)
}

// setColor puts v in the draft for the row being edited.
func (c *configModel) setColor(id, v string) {
	switch {
	case strings.HasPrefix(id, "color:"):
		c.colors[strings.TrimPrefix(id, "color:")] = v
	case strings.HasPrefix(id, "token:"):
		c.tokens[strings.TrimPrefix(id, "token:")] = v
	}
}

// --- preview ---

// startPreview writes the sample to a temporary folder and opens the real viewer on it.
func (c *configModel) startPreview(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	c.sampleDir = dir
	entries, _ := sampleFS.ReadDir("sample")
	for _, e := range entries {
		b, _ := sampleFS.ReadFile("sample/" + e.Name())
		if err := os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644); err != nil {
			return err
		}
	}
	ps := c.s
	ps.File, ps.Focus, ps.Orphans = "", "files", nil // the preview never saves anything, nor asks
	ps.Theme, ps.ThemeName = c.theme(), "draft-0"
	c.preview = newModel(dir, discover(dir), filepath.Join(dir, "guide.md"), ps)
	return nil
}

// restyle shows the draft in the preview: a new name each time, so a cached render of an older draft
// isn't reused.
func (c *configModel) restyle() tea.Cmd {
	c.gen++
	c.preview.sideW, c.preview.maxW = c.sidebar, c.maxW
	c.preview.setTheme(c.theme(), fmt.Sprintf("draft-%d", c.gen))
	_, cmd := c.preview.Update(previewRefresh{})
	return cmd
}

type previewRefresh struct{}

// showcase puts a find, a picked link and the overlay chosen with o on the preview, once it has a document.
func (c *configModel) showcase() {
	p := c.preview
	if p.doc == nil {
		return
	}
	if len(p.matches) == 0 {
		p.find.SetValue("render")
		p.search()
		if len(p.doc.Links) > 0 {
			p.link = 0
		}
	}
	p.showHelp, p.picking = c.over2 == 1, c.over2 == 2
	if p.showHelp && p.fullHelp == nil {
		p.fullHelp = p.helpLines(p.helpW())
	}
}

// --- layout ---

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
	formH := max(bodyH/2, 8)
	return 0, 2 + formH + 1, c.w, max(bodyH-formH-1, 3)
}

func (c *configModel) formH() int {
	bodyH := max(c.h-4, 4)
	if c.formW() < c.w {
		return bodyH
	}
	return max(bodyH/2, 8)
}

// --- Bubble Tea ---

func (c *configModel) Init() tea.Cmd { return tea.Batch(tea.RequestBackgroundColor, c.preview.Init()) }

func (c *configModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		c.w, c.h = msg.Width, msg.Height
		_, _, pw, ph := c.previewRect()
		_, cmd := c.preview.Update(tea.WindowSizeMsg{Width: pw, Height: ph})
		cmds = append(cmds, cmd)
	case tea.ColorProfileMsg: // the preview shows the depth chosen with p, not the terminal's
		return c, nil
	case tea.BackgroundColorMsg:
		r, g, b, _ := msg.RGBA()
		c.bg = fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
		_, cmd := c.preview.Update(msg)
		cmds = append(cmds, cmd)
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
		if m := msg.Mouse(); m.Button == tea.MouseWheelUp {
			c.move(-1)
		} else {
			c.move(1)
		}
	default: // the preview's own work: renders, loads, timers
		_, cmd := c.preview.Update(msg)
		cmds = append(cmds, cmd)
	}
	c.showcase()
	c.keepDraft()
	return c, tea.Batch(cmds...)
}

func (c *configModel) move(d int) {
	for i := c.cur + d; i >= 0 && i < len(c.rows); i += d {
		if c.rows[i].kind != rowSection {
			c.cur = i
			break
		}
	}
	h := c.formH()
	c.top = max(min(c.top, c.cur-1), c.cur-h+1, 0)
}

// key handles a key press; quit reports leaving the editor.
func (c *configModel) key(k tea.KeyPressMsg) (cmd tea.Cmd, quit bool) {
	s := k.String()
	if s == "ctrl+c" { // a draft of unsaved changes stays, offered next time
		return nil, true
	}
	switch {
	case c.found != nil:
		switch s {
		case "r":
			if err := c.restore(c.found); err != nil {
				c.msg = styles.Error.Wrap("✗ " + err.Error() + setAside(c.draft))
			} else {
				c.msg = styles.Success.Wrap("✓ ") + "draft restored"
			}
			c.found = nil
			return c.restyle(), false
		case "d":
			c.found = nil
			c.dropDraft()
			c.msg = "draft discarded"
		}
		return nil, false
	case len(c.orphans) > 0:
		switch s {
		case "y":
			n, err := len(c.orphans), config.RemoveOrphans(c.orphans)
			c.orphans = nil
			if err != nil {
				c.msg = styles.Error.Wrap("✗ " + err.Error())
				return nil, false
			}
			fresh, _ := config.Load(c.files...)
			fresh.HistoryFile, fresh.File = c.s.HistoryFile, c.s.File
			c.s = fresh
			c.msg = styles.Success.Wrap("✓ ") + fmt.Sprintf("removed %d missing theme(s) from your config", n)
		case "n", "esc":
			c.orphans = nil
		}
		return nil, false
	case c.choosing:
		return c.chooseKey(s), false
	case c.confirm:
		switch s {
		case "s", "y":
			if err := c.save(); err != nil {
				c.confirm, c.msg = false, styles.Error.Wrap("✗ "+err.Error())
				return nil, false
			}
			return nil, true
		case "d", "n":
			c.dropDraft()
			return nil, true
		case "esc":
			c.confirm = false
		}
		return nil, false
	case c.picker != nil:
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
			c.msg = styles.Warning.Wrap("! " + s + " can't be bound: it " + why)
		default:
			c.keys[action] = []string{s}
			if other := c.boundTo(s, action); other != "" {
				c.msg = styles.Warning.Wrap("! " + s + " is also bound to " + other)
			}
		}
		return nil, false
	case c.editing:
		switch s {
		case "enter":
			if v := c.nameIn.Value(); themeName.MatchString(v) {
				c.name = v
			} else {
				c.msg = styles.Warning.Wrap("! a theme name is lowercase letters, digits, - and _")
			}
			c.editing = false
		case "esc":
			c.editing = false
		default:
			var cmd tea.Cmd
			c.nameIn, cmd = c.nameIn.Update(k)
			return cmd, false
		}
		return nil, false
	}

	c.msg = ""
	r := c.rows[c.cur]
	switch s {
	case "esc", "q":
		if len(c.changes()) > 0 {
			c.confirm = true
			return nil, false
		}
		return nil, true
	case "ctrl+s":
		if err := c.save(); err != nil {
			c.msg = styles.Error.Wrap("✗ " + err.Error())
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
		case rowName:
			c.editing = true
			c.nameIn.SetValue(c.name)
			c.nameIn.CursorEnd()
			return c.nameIn.Focus(), false
		case rowColor:
			c.picker = c.pickerFor(r)
		case rowKey:
			c.binding = true
		case rowChoice:
			if r.id == "from" {
				c.openChooser()
				return nil, false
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

// unsetIfSame drops a draft colour that went back to what it was.
func (c *configModel) unsetIfSame(id, old string) {
	c.setColor(id, old)
	saved := c.s.Themes[c.from]
	switch {
	case strings.HasPrefix(id, "color:"):
		n := strings.TrimPrefix(id, "color:")
		if *saved.Palette.Fields()[n] == old {
			delete(c.colors, n)
		}
	case strings.HasPrefix(id, "token:"):
		n := strings.TrimPrefix(id, "token:")
		k := saved.Resolved()
		for _, f := range k.Fields() {
			if f.Name == n && *f.Ptr == old {
				delete(c.tokens, n)
			}
		}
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
	if c.choosing || len(c.orphans) > 0 { // keyboard driven
		return nil
	}
	if c.picker != nil {
		c.picker.click(m.Y-2-2, m.X-barX)
		c.setColor(c.rows[c.cur].id, c.picker.value())
		return c.restyle()
	}
	if m.X < c.formW() && m.Y >= 2 && m.Y < 2+c.formH() {
		if i := c.top + m.Y - 2; i < len(c.rows) && c.rows[i].kind != rowSection {
			c.cur = i
		}
	}
	return nil
}

func (c *configModel) View() tea.View {
	v := tea.NewView(c.view())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (c *configModel) view() string {
	if c.w < minW || c.h < minH {
		return pad("mark2 --config needs at least 40×10", c.w)
	}
	out := make([]string, c.h)
	head := styles.Accent.Wrap(" mark2 config") + styles.Muted.Wrap(" · editing ") + styles.Text.Wrap(config.TildePath(c.path))
	if c.over != "" {
		head += styles.Muted.Wrap(" over " + config.TildePath(c.over))
	}
	state := styles.Faint.Wrap("saved ")
	if n := len(c.changes()); n > 0 {
		state = styles.Warning.Wrap(fmt.Sprintf("● %d unsaved ", n))
	}
	out[0] = pad(head, c.w-ansi.StringWidth(state)) + state
	out[1] = styles.Faint.Wrap(strings.Repeat("─", c.w))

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
			line = pad(line, fw) + theme.Reset + styles.Pane.Rule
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
	if c.choosing {
		body := out[2 : c.h-2]
		overlayOn(body, c.preview.themeBox(c.chooseGroups, c.chooseSw, c.chooseG, c.chooseCur, "Based on", min(56, c.w), max(c.h-12, 3)), c.w)
	}
	out[c.h-2] = pad(c.footerMsg(), c.w)
	out[c.h-1] = pad(c.hints(), c.w)
	return strings.Join(out, "\n")
}

func (c *configModel) previewLabel(w int) string {
	overlays := []string{"no overlay", "help", "theme picker"}
	return pad(styles.Pane.Label.Wrap(" live preview")+styles.Muted.Wrap(" · as "+previewDepths[c.depth].name+" (p) · "+overlays[c.over2]+" (o)"), w)
}

// previewLines is the real mark2 view at w×h, brought down to the chosen colour depth.
func (c *configModel) previewLines(w, h int) []string {
	if c.preview.w != w || c.preview.h != h {
		return []string{pad(styles.Muted.Wrap(" sizing…"), w)}
	}
	v := c.preview.view()
	if p := previewDepths[c.depth].prof; p != colorprofile.TrueColor {
		var b bytes.Buffer
		cw := &colorprofile.Writer{Forward: &b, Profile: p}
		cw.WriteString(v)
		v = b.String()
	}
	return strings.Split(v, "\n")
}

func (c *configModel) form(w, h int) []string {
	if c.picker != nil {
		return c.picker.lines(w)
	}
	const labelW = 16
	var out []string
	for i := c.top; i < len(c.rows) && len(out) < h; i++ {
		r := c.rows[i]
		if r.kind == rowSection {
			out = append(out, pad(" "+styles.Pane.Label.Wrap(r.label), w))
			continue
		}
		val := c.value(r)
		switch {
		case r.kind == rowName && c.editing:
			val = c.nameIn.View()
		case r.kind == rowColor:
			shown := val
			if val == "" {
				shown = "terminal's own"
			}
			val = swatchOf(val, 2) + " " + shown
		case r.kind == rowKey && c.binding && i == c.cur:
			val = styles.Accent.Wrap("press a key… (esc cancels, backspace resets)")
		case r.kind == rowChoice || r.kind == rowNumber:
			val = "◂ " + val + " ▸"
		}
		mark := " "
		if c.changed(r) {
			mark = styles.Warning.Wrap("•")
		}
		text := "  " + pad(r.label, labelW) + mark + " " + val
		if i == c.cur {
			text = styles.List.Rail + " " + pad(r.label, labelW) + mark + " " + val
		}
		out = append(out, pad(text, w))
	}
	return out
}

func (c *configModel) footerMsg() string {
	if d := c.found; d != nil {
		return " " + styles.Warning.Wrap("unsaved changes to "+config.TildePath(d.Path)+" from "+d.When.Format("Jan 2 15:04")) +
			styles.Muted.Wrap(" · ") + styles.Accent.Wrap("r") + styles.Muted.Wrap(" restore · ") + styles.Accent.Wrap("d") + styles.Muted.Wrap(" discard")
	}
	if len(c.orphans) > 0 {
		names := make([]string, len(c.orphans))
		for i, o := range c.orphans {
			names[i] = o.String()
		}
		return " " + styles.Warning.Wrap("missing themes: "+strings.Join(names, "; ")) + styles.Muted.Wrap(" · ") + styles.Accent.Wrap("y") +
			styles.Muted.Wrap(" remove for good · ") + styles.Accent.Wrap("n") + styles.Muted.Wrap(" keep")
	}
	if c.confirm {
		return " " + styles.Warning.Wrap("unsaved changes") + styles.Muted.Wrap(" · ") + styles.Accent.Wrap("s") + styles.Muted.Wrap(" save and quit · ") + styles.Accent.Wrap("d") + styles.Muted.Wrap(" discard · ") + styles.Accent.Wrap("esc") + styles.Muted.Wrap(" keep editing")
	}
	return " " + c.msg
}

func (c *configModel) hints() string {
	k := func(key, desc string) string { return styles.Accent.Wrap(key) + " " + styles.Muted.Wrap(desc) + "   " }
	switch {
	case c.picker != nil:
		return " " + k("↑/↓", "slider") + k("←/→", "change (shift ×10)") + k("click", "set") + k("enter", "keep") + k("esc", "cancel")
	case c.editing:
		return " " + k("enter", "keep") + k("esc", "cancel")
	case c.choosing:
		return " " + k("↑/↓", "theme (previewed)") + k("←/→ tab", "dark/light/custom") + k("enter", "keep") + k("esc", "cancel")
	}
	return " " + k("↑/↓", "field") + k("←/→", "change") + k("enter", "edit") + k("⌫", "reset") + k("a", "all tokens") + k("p", "depth") + k("o", "overlay") + k("ctrl+s", "save") + k("esc", "quit")
}

// runEditor is mark2 --config: the editor on path, with the files read under it.
func runEditor(path string, files []string, s config.Settings, warnings []string) error {
	c := newConfigModel(path, files, s)
	draft, sample := editorFiles()
	c.draft = draft
	if err := c.startPreview(sample); err != nil {
		return err
	}
	if len(warnings) > 0 {
		c.msg = styles.Warning.Wrap("! config: " + strings.Join(warnings, "; "))
	}
	switch found, err := findDraft(draft); {
	case err != nil:
		c.msg = styles.Warning.Wrap("! " + err.Error() + setAside(draft))
	default:
		c.found = found
	}
	_, err := tea.NewProgram(c).Run()
	os.RemoveAll(sample) // not reached when killed: the next run reuses the folder
	return err
}
