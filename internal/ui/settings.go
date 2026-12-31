package ui

import (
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

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	glamourstyles "charm.land/glamour/v2/styles"
	"charm.land/huh/v2"
	chromastyles "github.com/alecthomas/chroma/v2/styles"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/history"
	"github.com/IsMikeTaken/mcat/internal/theme"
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
		return strconv.Itoa(c.sidebar)
	case r.id == "maxw":
		if c.maxW == 0 {
			return "no limit"
		}
		return strconv.Itoa(c.maxW)
	case r.id == "focus":
		return c.focus
	case r.id == "popup":
		return c.popup
	case r.id == "remember":
		return c.remember
	case strings.HasPrefix(r.id, "color:"):
		return *t.Fields()[strings.TrimPrefix(r.id, "color:")]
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
		return c.focus != c.s.Focus && (c.s.Focus != "" || c.focus != "files")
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
	if c.focus != c.s.Focus && (c.s.Focus != "" || c.focus != "files") {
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
			return fmt.Errorf("saved, but couldn't remove %s: %w", config.TildePath(s.HistoryFile), err)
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

func (c *configModel) Init() tea.Cmd { return c.preview.Init() }

// unsetIfSame drops a draft colour that went back to what it was.
func (c *configModel) unsetIfSame(id, old string) {
	c.setColor(id, old)
	saved := c.s.Themes[c.from]
	switch {
	case strings.HasPrefix(id, "color:"):
		n := strings.TrimPrefix(id, "color:")
		if *saved.Fields()[n] == old {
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
	_ = os.RemoveAll(sample) // not reached when killed: the next run reuses the folder
	return err
}
