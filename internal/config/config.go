// Package config reads and writes the configuration: ~/.config/mcat/config.yaml, ./.mcat.yaml over it,
// and one YAML file per theme in themes/. Writes keep the file's comments and order and are atomic.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	glamourstyles "charm.land/glamour/v2/styles"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
	"go.yaml.in/yaml/v3"

	"github.com/IsMikeTaken/mcat/internal/doc"
	"github.com/IsMikeTaken/mcat/internal/keys"
	"github.com/IsMikeTaken/mcat/internal/theme"
)

// Config is the user's config file. Every field is optional; missing ones keep the defaults.
type Config struct {
	Theme struct {
		Name   string    `yaml:"name"`
		Colors yaml.Node `yaml:"colors"` // no longer allowed: it changed a built-in theme; only read to explain that
	} `yaml:"theme"`
	Themes map[string]customTheme `yaml:"themes"`
	Keys   map[string][]string    `yaml:"keys"`
	Layout struct {
		SidebarWidth int    `yaml:"sidebar_width"`
		MaxWidth     *int   `yaml:"max_width"`  // mcat only; 0 means no limit
		Focus        string `yaml:"focus"`      // files, contents or document
		CopyPopup    *bool  `yaml:"copy_popup"` // mcat only; false shows a copied code block in the status bar
		LineNumbers  *bool  `yaml:"line_numbers"`
		Sidebar      string `yaml:"sidebar"` // left, right or tabs
	} `yaml:"layout"`
	Files  []Rule `yaml:"files"`
	Browse struct {
		Hidden bool     `yaml:"hidden"` // list hidden files and folders too
		Ignore []string `yaml:"ignore"` // globs of names or paths to leave out
	} `yaml:"browse"`
	History struct {
		Remember *bool `yaml:"remember"` // keep the last file and place per opened path in history.json
	} `yaml:"history"`
}

// Generated is a theme's markdown or code style drawn from the theme's tokens (mcat only).
const Generated = "generated"

// customTheme is a copy of another theme with some changes.
type customTheme struct {
	From     string    `yaml:"from"`     // theme to copy: built-in or another custom one; monochrome if empty
	Markdown string    `yaml:"markdown"` // glamour style: dark, light, dracula, tokyo-night, pink, ascii, notty
	Code     string    `yaml:"code"`     // chroma style, e.g. monokai, nord, github-dark
	Colors   yaml.Node `yaml:"colors"`   // decoded over the copied palette, so only listed colours change
	Tokens   yaml.Node `yaml:"tokens"`   // mcat only: design tokens over the copied theme's own or derived ones
}

// Settings is a config resolved against the defaults: what the UI actually uses.
type Settings struct {
	Themes       map[string]theme.Theme // built-in plus the config's own
	ThemeName    string
	Theme        theme.Theme
	Keys         keys.KeyMap
	SidebarWidth int
	MaxWidth     int // widest the document's lines get, 0 for no limit
	Focus        string
	CopyPopup    bool // a popup confirms a copied code block; otherwise the status bar does
	LineNumbers  bool // beside code, data and tables
	Sidebar      string
	Rules        []Rule // how matching files are read, a later one winning
	Hidden       bool
	Ignore       []string
	Remember     bool // history.remember
	// ForgetHistory: the history is off and the global config says so itself; only then is the file deleted.
	ForgetHistory bool
	HistoryFile   string   // where the history is kept; set by ui.Run only, so "" (tests) touches nothing
	BookmarksFile string   // where bookmarks are kept, set likewise
	Orphans       []Orphan // themes named or kept in the config that can't be shown, offered for removal
	File          string   // where remembered settings are written; "" writes nothing (tests)
}

// Defaults is the settings with no config file: the built-in themes and keys.
func Defaults() Settings {
	return Settings{Themes: maps.Clone(theme.Builtin), ThemeName: "ember", Theme: theme.Builtin["ember"], Keys: keys.DefaultKeyMap(), SidebarWidth: 24, MaxWidth: 88, CopyPopup: true, LineNumbers: true, Sidebar: "left"}
}

// Path is the global config file: $MCAT_CONFIG, or config.yaml in the user's config folder.
func Path() string {
	if p := os.Getenv("MCAT_CONFIG"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir() // $XDG_CONFIG_HOME or ~/.config on Linux
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "mcat", "config.yaml")
}

// ThemesDir is the themes folder beside the first config file (the global one), "" when there is none.
func ThemesDir(paths []string) string {
	if len(paths) == 0 || paths[0] == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(paths[0]), "themes")
}

// readThemes reads your own themes from dir: one YAML file per theme, named after it (neon.yaml is
// neon), holding what a theme under themes: holds. A file that isn't valid YAML is skipped and reported.
func readThemes(dir string, staged map[string][]byte) (map[string]customTheme, []string) {
	out := map[string]customTheme{}
	if dir == "" {
		return out, nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if len(staged) > 0 {
		realDir := resolvedPath(dir)
		for path := range staged {
			if filepath.Dir(path) == realDir && filepath.Ext(path) == ".yaml" {
				logical := filepath.Join(dir, filepath.Base(path))
				if !slices.Contains(files, logical) {
					files = append(files, logical)
				}
			}
		}
		slices.Sort(files)
	}
	var warnings []string
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".yaml")
		if strings.HasPrefix(name, ".") { // half-written saves (writeAtomic) and hidden files
			continue
		}
		var ct customTheme
		b, err := readConfigFile(f, staged)
		if err == nil {
			err = yaml.Unmarshal(b, &ct)
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v (skipped)", TildePath(f), err))
			continue
		}
		out[name] = ct
	}
	return out, warnings
}

// Load never fails: a missing file means defaults, and anything wrong falls back to the default for
// that part and comes back as a warning. Files are read in order into one config, so a later file (the
// local .mcat.yaml) overrides what it sets and keeps the rest; custom themes and keys from all of them
// are kept, a later file winning on the same name. Your own themes are read from the themes folder
// beside the first file too (readThemes).
func Load(paths ...string) (Settings, []string) {
	return load(nil, paths)
}

func readConfigFile(path string, staged map[string][]byte) ([]byte, error) {
	if len(staged) > 0 && path != "" {
		if b, ok := staged[resolvedPath(path)]; ok {
			return b, nil
		}
	}
	return os.ReadFile(path)
}

func load(staged map[string][]byte, paths []string) (Settings, []string) {
	l := loader{s: Defaults(), themeFrom: map[string]string{}}
	for i, path := range paths {
		l.readFile(path, i == 0, staged)
	}
	l.loadThemes(ThemesDir(paths), staged)
	l.warnings = append(l.warnings, l.s.Keys.Rebind(l.c.Keys)...)
	l.setLayout()
	l.s.Hidden, l.s.Ignore = l.c.Browse.Hidden, l.c.Browse.Ignore
	l.s.Remember = l.c.History.Remember != nil && *l.c.History.Remember
	l.s.ForgetHistory = l.globalOff && !l.s.Remember
	slices.Sort(l.warnings) // map order is random; keep messages stable
	return l.s, l.warnings
}

// loader collects the config files into c and resolves them into s.
type loader struct {
	c         Config
	s         Settings
	warnings  []string
	nameFrom  string            // the file that set theme.name
	themeFrom map[string]string // the file each theme under themes: is in
	globalOff bool              // the global file turns the history off
}

func (l *loader) warn(format string, a ...any) {
	l.warnings = append(l.warnings, fmt.Sprintf(format, a...))
}

// readFile lays one config file over what is read so far. A missing file changes nothing.
func (l *loader) readFile(path string, global bool, staged map[string][]byte) {
	b, err := readConfigFile(path, staged)
	if path == "" || errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		l.warnings = append(l.warnings, err.Error())
		return
	}
	var one Config
	if err := yaml.Unmarshal(b, &one); err != nil { // checked apart, so a broken file changes nothing
		l.warn("%s: %v (skipped)", path, err)
		return
	}
	if global && one.History.Remember != nil {
		l.globalOff = !*one.History.Remember
	}
	if one.Theme.Name != "" {
		l.nameFrom = path
	}
	for name := range one.Themes {
		l.themeFrom[name] = path
	}
	for _, r := range one.Files {
		l.addRule(r, path)
	}
	_ = yaml.Unmarshal(b, &l.c) // the same bytes were valid just above
}

func (l *loader) addRule(r Rule, path string) {
	switch {
	case r.Match == "":
		l.warn("%s: a files: entry without match (skipped)", TildePath(path))
	case r.As != "" && !slices.Contains(doc.Formats, r.As):
		l.warn("files %s: unknown format %q, use one of %v", r.Match, r.As, doc.Formats)
	case r.View != "" && r.View != "rendered" && r.View != "source":
		l.warn("files %s: view %q, use rendered or source", r.Match, r.View)
	default:
		l.s.Rules = append(l.s.Rules, r)
	}
}

// loadThemes builds your own themes, from the themes folder dir and from under themes:, and picks the one
// that theme.name asks for. What can't be built or found is offered for removal.
func (l *loader) loadThemes(dir string, staged map[string][]byte) {
	files, warnings := readThemes(dir, staged)
	l.warnings = append(l.warnings, warnings...)
	custom := maps.Clone(files)
	for name, ct := range l.c.Themes { // a theme file wins: it is what mcat --config saves
		if _, ok := files[name]; ok {
			l.warn("theme %s is both in themes/%s.yaml and under themes: in the config; the file is used", name, name)
		} else {
			custom[name] = ct
		}
	}
	names := slices.Sorted(maps.Keys(custom))
	for _, name := range names {
		l.warnings = append(l.warnings, resolveTheme(name, custom, l.s.Themes, nil)...)
	}
	for _, name := range names {
		if _, built := l.s.Themes[name]; built {
			continue
		}
		o := Orphan{name, l.themeFrom[name], []string{"themes", name}}
		if _, isFile := files[name]; isFile {
			o = Orphan{name, filepath.Join(dir, name+".yaml"), nil}
		}
		l.s.Orphans = append(l.s.Orphans, o)
	}
	if !l.c.Theme.Colors.IsZero() {
		l.warn("theme.colors is not allowed: built-in themes can't be changed; copy one into a file in the themes folder with from: and change the copy")
	}
	l.pickTheme(l.c.Theme.Name)
}

func (l *loader) pickTheme(name string) {
	if name == "" {
		return
	}
	if t, ok := l.s.Themes[name]; ok {
		l.s.Theme, l.s.ThemeName = t, name
		return
	}
	l.warn("unknown theme %q, use one of %v", name, ThemeNames(l.s.Themes))
	l.s.Orphans = append(l.s.Orphans, Orphan{name, l.nameFrom, []string{"theme", "name"}})
}

func (l *loader) setLayout() {
	layout := l.c.Layout
	switch w := layout.MaxWidth; {
	case w == nil:
	case *w == 0 || *w >= 40:
		l.s.MaxWidth = *w
	default:
		l.warn("layout max_width %d: use 0 for no limit, or 40 or more", *w)
	}
	if w := layout.SidebarWidth; w != 0 {
		l.s.SidebarWidth = max(min(w, 80), 16)
	}
	if layout.CopyPopup != nil {
		l.s.CopyPopup = *layout.CopyPopup
	}
	if layout.LineNumbers != nil {
		l.s.LineNumbers = *layout.LineNumbers
	}
	switch layout.Sidebar {
	case "":
	case "left", "right", "tabs":
		l.s.Sidebar = layout.Sidebar
	default:
		l.warn("layout sidebar %q, use left, right or tabs", layout.Sidebar)
	}
	switch layout.Focus {
	case "", "files", "contents", "document":
		l.s.Focus = layout.Focus
	default:
		l.warn("layout focus %q, use files, contents or document", layout.Focus)
	}
}

// Orphan is a theme the config names or holds that can't be shown: theme.name naming a theme that
// doesn't exist (one renamed or no longer built in), or one of your themes that copies one that doesn't
// (directly, through another, or in a loop). The UI asks whether to remove it.
type Orphan struct {
	name string
	file string   // the file it is in
	keys []string // its place in file; nil when the file is the theme
}

// String names the theme and why it can't be shown.
func (o Orphan) String() string {
	switch {
	case o.keys == nil:
		return "theme file " + TildePath(o.file)
	case o.keys[0] == "theme":
		return fmt.Sprintf("theme.name: %s in %s", o.name, TildePath(o.file))
	}
	return fmt.Sprintf("themes: %s in %s", o.name, TildePath(o.file))
}

// RemoveOrphans takes each out of its file, or deletes its theme file. It removes what it can.
func RemoveOrphans(orphans []Orphan) error {
	var errs []error
	for _, o := range orphans {
		err := error(nil)
		if o.keys == nil {
			if err = os.Remove(o.file); errors.Is(err, fs.ErrNotExist) {
				err = nil
			}
		} else {
			err = unsetConfig(o.file, o.keys)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// resolveTheme builds the custom theme `name` into out, first building the custom theme it copies from.
// seen guards against themes that copy each other in a loop.
func resolveTheme(name string, custom map[string]customTheme, out map[string]theme.Theme, seen []string) []string {
	if _, done := out[name]; done && !slices.Contains(seen, name) {
		if _, builtIn := theme.Builtin[name]; builtIn && len(seen) == 0 {
			return []string{fmt.Sprintf("theme %s is built in and can't be changed; copy it under a new name with from: %s", name, name)}
		}
		return nil
	}
	if slices.Contains(seen, name) {
		return []string{fmt.Sprintf("theme %s: copies itself through %v", name, seen)}
	}
	ct := custom[name]
	if ct.From == "" {
		ct.From = "monochrome"
	}
	if _, isCustom := custom[ct.From]; isCustom {
		if w := resolveTheme(ct.From, custom, out, append(seen, name)); len(w) > 0 {
			return w
		}
	}
	t, ok := out[ct.From]
	if !ok {
		return []string{fmt.Sprintf("theme %s: can't copy unknown theme %q", name, ct.From)}
	}
	var warnings []string
	if _, ok := glamourstyles.DefaultStyles[ct.Markdown]; ok || ct.Markdown == Generated {
		t.Markdown = strings.TrimPrefix(ct.Markdown, Generated)
	} else if ct.Markdown != "" {
		warnings = append(warnings, fmt.Sprintf("theme %s: unknown markdown style %q", name, ct.Markdown))
	}
	if _, ok := chromastyles.Registry[ct.Code]; ok || ct.Code == Generated {
		t.Code = strings.TrimPrefix(ct.Code, Generated)
	} else if ct.Code != "" {
		warnings = append(warnings, fmt.Sprintf("theme %s: unknown code style %q", name, ct.Code))
	}
	var w []string
	t.Palette, w = decodeColors(&ct.Colors, t.Palette, "theme "+name)
	if !ct.Colors.IsZero() {
		t.Tokens = nil // the changed palette is what the copy is drawn from
	}
	if !ct.Tokens.IsZero() {
		k, tw := decodeTokens(&ct.Tokens, t.Resolved(), "theme "+name)
		t.Tokens, w = &k, append(w, tw...)
	}
	out[name] = t
	return append(warnings, w...)
}

// decodeColors lays the colours in node over base; a colour that isn't valid keeps base's and is reported.
func decodeColors(node *yaml.Node, base theme.Palette, where string) (theme.Palette, []string) {
	if node.IsZero() {
		return base, nil
	}
	p := base
	if err := node.Decode(&p); err != nil {
		return base, []string{fmt.Sprintf("%s: %v", where, err)}
	}
	var warnings []string
	for name, v := range p.Fields() {
		if c, ok := theme.ColorOf(*v); *v != "" && !ok {
			warnings = append(warnings, fmt.Sprintf("%s: %s %q is not #rgb, #rrggbb, hsl() or 0-255", where, name, *v))
			*v = *base.Fields()[name]
		} else {
			*v = c
		}
	}
	return p, warnings
}

// decodeTokens lays the tokens in node over base. An unknown name or a colour that isn't valid is
// reported, and the token keeps base's value.
func decodeTokens(node *yaml.Node, base theme.Tokens, where string) (theme.Tokens, []string) {
	k := base
	if err := node.Decode(&k); err != nil {
		return base, []string{fmt.Sprintf("%s: tokens: %v", where, err)}
	}
	var warnings []string
	known := map[string]bool{}
	for i, f := range k.Fields() {
		known[f.Name] = true
		if c, ok := theme.ColorOf(*f.Ptr); *f.Ptr != "" && !ok {
			warnings = append(warnings, fmt.Sprintf("%s: token %s %q is not #rgb, #rrggbb, hsl() or 0-255", where, f.Name, *f.Ptr))
			*f.Ptr = *base.Fields()[i].Ptr
		} else {
			*f.Ptr = c
		}
	}
	var check func(n *yaml.Node, prefix string)
	check = func(n *yaml.Node, prefix string) {
		for i := 0; i+1 < len(n.Content); i += 2 {
			name, v := prefix+n.Content[i].Value, n.Content[i+1]
			switch {
			case name == "syntax" && v.Kind == yaml.MappingNode:
				check(v, "syntax.")
			case !known[name]:
				warnings = append(warnings, fmt.Sprintf("%s: unknown token %q", where, name))
			}
		}
	}
	check(node, "")
	return k, warnings
}

// ThemeNames lists the themes by name, sorted.
func ThemeNames(ts map[string]theme.Theme) []string { return slices.Sorted(maps.Keys(ts)) }
