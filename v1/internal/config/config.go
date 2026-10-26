// Package config reads and writes the configuration: ~/.config/mark/config.yaml, ./.mark.yaml over it,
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

	chromastyles "github.com/alecthomas/chroma/v2/styles"
	glamourstyles "github.com/charmbracelet/glamour/styles"
	"gopkg.in/yaml.v3"

	"mark/internal/keys"
	"mark/internal/theme"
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
		Focus        string `yaml:"focus"` // files, contents or document
	} `yaml:"layout"`
	History struct {
		Remember bool `yaml:"remember"` // keep the last file and place per opened path in history.json
	} `yaml:"history"`
}

// customTheme is a copy of another theme with some changes.
type customTheme struct {
	From     string    `yaml:"from"`     // theme to copy: built-in or another custom one; monochrome if empty
	Markdown string    `yaml:"markdown"` // glamour style: dark, light, dracula, tokyo-night, pink, ascii, notty
	Code     string    `yaml:"code"`     // chroma style, e.g. monokai, nord, github-dark
	Colors   yaml.Node `yaml:"colors"`   // decoded over the copied palette, so only listed colours change
}

// Settings is a config resolved against the defaults: what the UI actually uses.
type Settings struct {
	Themes       map[string]theme.Theme // built-in plus the config's own
	ThemeName    string
	Theme        theme.Theme
	Keys         keys.KeyMap
	SidebarWidth int
	Focus        string
	File         string   // where remembered settings are written; "" writes nothing (tests)
	Remember     bool     // history.remember
	HistoryFile  string   // where the history is kept; set by main only, so "" (tests) touches nothing
	Orphans      []Orphan // themes named or kept in the config that can't be shown, offered for removal
}

// Defaults is the settings with no config file: the built-in themes and keys.
func Defaults() Settings {
	return Settings{Themes: maps.Clone(theme.Builtin), ThemeName: "monochrome", Theme: theme.Builtin["monochrome"], Keys: keys.DefaultKeyMap(), SidebarWidth: 24}
}

// Path is the global config file: $MARK_CONFIG, or config.yaml in the user's config folder.
func Path() string {
	if p := os.Getenv("MARK_CONFIG"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir() // $XDG_CONFIG_HOME or ~/.config on Linux
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "mark", "config.yaml")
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
func readThemes(dir string) (map[string]customTheme, []string) {
	out := map[string]customTheme{}
	if dir == "" {
		return out, nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
	var warnings []string
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".yaml")
		if strings.HasPrefix(name, ".") { // half-written saves (writeAtomic) and hidden files
			continue
		}
		var ct customTheme
		b, err := os.ReadFile(f)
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
// local .mark.yaml) overrides what it sets and keeps the rest; custom themes and keys from all of them
// are kept, a later file winning on the same name. Your own themes are read from the themes folder
// beside the first file too (readThemes).
func Load(paths ...string) (Settings, []string) {
	s := Defaults()
	var c Config
	var warnings []string
	nameFrom, themeFrom := "", map[string]string{} // which file set theme.name, and each theme under themes:
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if path == "" || errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		var one Config
		if err := yaml.Unmarshal(b, &one); err != nil { // checked apart, so a broken file changes nothing
			warnings = append(warnings, fmt.Sprintf("%s: %v (skipped)", path, err))
			continue
		}
		if one.Theme.Name != "" {
			nameFrom = path
		}
		for n := range one.Themes {
			themeFrom[n] = path
		}
		yaml.Unmarshal(b, &c)
	}

	files, w := readThemes(ThemesDir(paths))
	warnings = append(warnings, w...)
	custom := maps.Clone(files)
	for name, ct := range c.Themes { // a theme file wins: it is what mark2 --config saves
		if _, ok := files[name]; ok {
			warnings = append(warnings, fmt.Sprintf("theme %s is both in themes/%s.yaml and under themes: in the config; the file is used", name, name))
		} else {
			custom[name] = ct
		}
	}
	for _, name := range slices.Sorted(maps.Keys(custom)) {
		warnings = append(warnings, resolveTheme(name, custom, s.Themes, nil)...)
	}
	for _, name := range slices.Sorted(maps.Keys(custom)) { // themes that couldn't be built: offered for removal
		_, built := s.Themes[name]
		_, isFile := files[name]
		switch {
		case built:
		case isFile || themeFrom[name] == "":
			s.Orphans = append(s.Orphans, Orphan{name, filepath.Join(ThemesDir(paths), name+".yaml"), nil})
		default:
			s.Orphans = append(s.Orphans, Orphan{name, themeFrom[name], []string{"themes", name}})
		}
	}
	if !c.Theme.Colors.IsZero() {
		warnings = append(warnings, "theme.colors is not allowed: built-in themes can't be changed; copy one into a file in the themes folder with from: and change the copy")
	}
	if c.Theme.Name != "" {
		if t, ok := s.Themes[c.Theme.Name]; ok {
			s.Theme, s.ThemeName = t, c.Theme.Name
		} else {
			warnings = append(warnings, fmt.Sprintf("unknown theme %q, use one of %v", c.Theme.Name, ThemeNames(s.Themes)))
			s.Orphans = append(s.Orphans, Orphan{c.Theme.Name, nameFrom, []string{"theme", "name"}})
		}
	}
	warnings = append(warnings, s.Keys.Rebind(c.Keys)...)
	s.Remember = c.History.Remember
	if w := c.Layout.SidebarWidth; w != 0 {
		s.SidebarWidth = max(min(w, 80), 16)
	}
	switch c.Layout.Focus {
	case "", "files", "contents", "document":
		s.Focus = c.Layout.Focus
	default:
		warnings = append(warnings, fmt.Sprintf("layout focus %q, use files, contents or document", c.Layout.Focus))
	}
	slices.Sort(warnings) // map order is random; keep messages stable
	return s, warnings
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
	if _, ok := glamourstyles.DefaultStyles[ct.Markdown]; ok {
		t.Markdown = ct.Markdown
	} else if ct.Markdown != "" {
		warnings = append(warnings, fmt.Sprintf("theme %s: unknown markdown style %q", name, ct.Markdown))
	}
	if _, ok := chromastyles.Registry[ct.Code]; ok {
		t.Code = ct.Code
	} else if ct.Code != "" {
		warnings = append(warnings, fmt.Sprintf("theme %s: unknown code style %q", name, ct.Code))
	}
	var w []string
	t.Palette, w = decodeColors(&ct.Colors, t.Palette, "theme "+name)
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

// ThemeNames lists the themes by name, sorted.
func ThemeNames(ts map[string]theme.Theme) []string { return slices.Sorted(maps.Keys(ts)) }
