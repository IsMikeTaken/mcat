package main

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	glamourstyles "charm.land/glamour/v2/styles"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"mcat/internal/config"
	"mcat/internal/history"
	"mcat/internal/keys"
	"mcat/internal/theme"
)

// mcat --config: a form for the settings and a theme, beside the real mcat drawing a sample document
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
	chrome     theme.Styles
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
	cur               int
	formViewport      viewport.Model
	w, h              int
	field             huh.Field
	fieldID           string
	previewOnly       bool
	picker            *colorPicker
	binding           bool // waiting for a key to bind
	recoveryPrompt    *huh.Confirm
	confirm           *huh.Confirm // quitting with unsaved changes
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
	chooseFilter       themeFilter
	chooseSw           map[string]string
	chooseOld          [3]string // from, markdown, code
}

func newConfigModel(path string, files []string, s config.Settings) *configModel {
	c := &configModel{formViewport: viewport.New(), chrome: theme.NewStyles(s.Theme, false, false), path: path, files: files, s: s, colors: map[string]string{}, tokens: map[string]string{}, keys: map[string][]string{}, use: true}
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
	previous := ""
	if c.cur >= 0 && c.cur < len(c.rows) {
		previous = c.rows[c.cur].id
	}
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
	if previous != "" {
		for i, r := range c.rows {
			if r.id == previous {
				c.cur = i
				break
			}
		}
	}
	c.cur = min(max(c.cur, 1), len(c.rows)-1)
	for c.rows[c.cur].kind == rowSection {
		c.cur++
	}
	c.formViewport.SetContentLines(make([]string, len(c.rows)))
	c.revealField()
}

func (c *configModel) revealField() {
	h := c.formH()
	c.formViewport.SetHeight(h)
	c.formViewport.SetYOffset(max(min(c.formViewport.YOffset(), c.cur-1), c.cur-h+1))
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
		return yesNo(c.advanced, "all design tokens (mcat)", "the 9 palette colours")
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
	edits := make([]config.Edit, 0, len(ch))
	for _, x := range ch {
		path, keys := c.path, x.keys
		if keys[0] == "themes" { // your themes are files of their own, in the themes folder
			if config.ThemesDir(c.files) == "" {
				return fmt.Errorf("no themes folder to save %s in", c.name)
			}
			path, keys = filepath.Join(config.ThemesDir(c.files), keys[1]+".yaml"), keys[2:]
		}
		edits = append(edits, config.Edit{Path: path, Keys: keys, Value: x.value})
		if !slices.Contains(wrote, config.TildePath(path)) {
			wrote = append(wrote, config.TildePath(path))
		}
	}
	var s config.Settings
	if err := config.Apply(edits, func(load func(...string) (config.Settings, []string)) error {
		var warnings []string
		s, warnings = load(c.files...)
		if len(warnings) > 0 {
			return fmt.Errorf("config warns: %s", strings.Join(warnings, "; "))
		}
		return nil
	}); err != nil {
		return err
	}
	s.HistoryFile = c.s.HistoryFile
	if s.ForgetHistory && s.HistoryFile != "" { // opted out: the history goes at once
		if _, err := history.Forget(s.HistoryFile); err != nil {
			return fmt.Errorf("saved, but couldn't remove %s: %v", config.TildePath(s.HistoryFile), err)
		}
	}
	if slices.ContainsFunc(ch, func(x change) bool { return x.keys[0] == "themes" }) {
		c.from = c.name // the saved theme is now the one being edited, in place
	}
	c.s, c.colors, c.tokens, c.keys = s, map[string]string{}, map[string]string{}, map[string][]string{}
	base := s.Themes[c.from]
	c.markdown, c.code = base.Markdown, base.Code
	c.msg = c.chrome.Success.Wrap("✓ ") + fmt.Sprintf("saved %d setting(s) to %s", len(ch), strings.Join(wrote, " and "))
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

// setFrom bases the draft on theme name, which brings its own markdown and code c.chrome.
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
	if p.find.Value() == "" {
		p.find.SetValue("render")
		p.search()
		if len(p.doc.Links) > 0 {
			p.link = 0
		}
	}
	p.showHelp, p.picking = c.over2 == 1, c.over2 == 2
	if p.showHelp && p.fullHelp == nil {
		p.refreshHelp()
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

// --- Bubble Tea ---

func (c *configModel) Init() tea.Cmd { return c.preview.Init() }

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
func (c *configModel) compactPreview() bool { return c.previewOnly && c.w < 100 && c.h < 24 }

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

func (c *configModel) previewLabel(w int) string {
	overlays := []string{"no overlay", "help", "theme picker"}
	return pad(c.chrome.Pane.Label.Wrap(" live preview")+c.chrome.Muted.Wrap(" · as "+previewDepths[c.depth].name+" (p) · "+overlays[c.over2]+" (o)"), w)
}

// previewLines is the real mcat view at w×h, brought down to the chosen colour depth.
func (c *configModel) previewLines(w, h int) []string {
	if c.preview.w != w || c.preview.h != h {
		return []string{pad(c.chrome.Muted.Wrap(" sizing…"), w)}
	}
	v := c.preview.page.Paint(c.preview.view(), c.preview.w)
	if p := previewDepths[c.depth].prof; p != colorprofile.TrueColor {
		var b bytes.Buffer
		cw := &colorprofile.Writer{Forward: &b, Profile: p}
		cw.WriteString(v)
		v = b.String()
	}
	return strings.Split(v, "\n")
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

// runEditor is mcat --config: the editor on path, with the files read under it.
func runEditor(path string, files []string, s config.Settings, warnings []string) error {
	target, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if path == "" {
		return errors.New("no config file")
	}
	c := newConfigModel(path, files, s)
	c.path = target
	draft, sample := editorFiles(target)
	if sample == "" {
		return errors.New("no config directory for the editor preview")
	}
	c.draft = draft
	if err := c.startPreview(sample); err != nil {
		return err
	}
	if len(warnings) > 0 {
		c.msg = c.chrome.Warning.Wrap("! config: " + strings.Join(warnings, "; "))
	}
	switch found, err := findDraft(draft); {
	case err != nil:
		c.msg = c.chrome.Warning.Wrap("! " + err.Error() + setAside(draft))
	default:
		c.found = found
	}
	_, err = tea.NewProgram(c).Run()
	os.RemoveAll(sample) // not reached when killed: the next run reuses the folder
	return err
}
