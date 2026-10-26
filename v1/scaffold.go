package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"mark/internal/config"
)

// cliArgs is what was asked for on the command line.
type cliArgs struct {
	path   string
	config bool // --config: set up the config file instead of viewing
	global bool // --global: the global config rather than ./.mark.yaml
}

var errHelp = errors.New("help")

// errVersion is -v or --version: print the version and stop.
var errVersion = errors.New("version")

// parseArgs reads `[--config [--global]] [path]`, flags before or after the path; `--` ends the flags.
func parseArgs(argv []string) (cliArgs, error) {
	a, seen, flags := cliArgs{path: "."}, false, true
	for _, s := range argv {
		switch {
		case flags && s == "--":
			flags = false
		case flags && (s == "--config" || s == "-c"):
			a.config = true
		case flags && (s == "--global" || s == "-g"):
			a.global = true
		case flags && (s == "-h" || s == "--help"):
			return a, errHelp
		case flags && (s == "-v" || s == "--version"):
			return a, errVersion
		case flags && strings.HasPrefix(s, "-") && s != "-":
			return a, fmt.Errorf("unknown option %s", s)
		case seen:
			return a, errors.New("one file or directory at a time")
		default:
			a.path, seen = s, true
		}
	}
	if a.global && !a.config {
		return a, errors.New("--global goes with --config")
	}
	return a, nil
}

// scaffold writes a starter config to path, unless there is one: the common settings with their current
// values, and every key action commented out with its keys, so it's ready to edit. created says whether
// it wrote one. mark has no config editor (mark2 has, with --config); the file opens in your editor.
func scaffold(path string, s config.Settings) (created bool, err error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	var b strings.Builder
	b.WriteString(`# mark config, made by mark --config. Every setting is optional: delete what you don't change.
# mark reads ~/.config/mark/config.yaml, then ./.mark.yaml on top of it: a setting in the local file
# wins. Press ctrl+r in mark to reload after editing. All settings: config.example.yaml.
# mark2 reads this file too, and a few more settings mark ignores: layout.max_width, and tokens:
# under a custom theme. mark2 --config edits them, with a colour picker and a live preview.

theme:
  # a built-in theme or one of your own; press t in mark to preview them (enter keeps one, here)
`)
	fmt.Fprintf(&b, "  name: %s\n", s.ThemeName)
	fmt.Fprintf(&b, `
# Your own themes: one file each in the themes folder beside the global config (usually
# ~/.config/mark/themes/), named after the theme: my-theme.yaml is my-theme. Copy one with from: and
# change what you list. Colours are "#rrggbb", "#rgb", "hsl(h s%% l%%)" or an ANSI number; what you
# leave out keeps the copied colour. For example:
#
# from: %s
# markdown: dark   # glamour style: dark, light, dracula, tokyo-night, pink, ascii, notty
# code: monokai    # any chroma style: monokai, nord, github-dark, dracula, ...
# colors:
`, s.ThemeName)
	p := s.Theme.Palette
	for _, name := range []string{"text", "muted", "accent", "border_active", "border_inactive", "selection", "match", "code_border", "warning"} {
		if v := *p.Fields()[name]; v != "" {
			fmt.Fprintf(&b, "#   %s: %q\n", name, v)
		}
	}
	fmt.Fprintf(&b, `
layout:
  sidebar_width: %d   # minimum width in cells (16-80); it widens to fit file names
  # focus: files      # pane focused at start: files, contents or document

# History: remember the last file and place for each file or folder you open (history/history.json
# beside the global config). Off by default; turning it off deletes the file. ? lists where it is.
history:
  remember: false

# Keys: uncomment an action and list the keys you want for it.
keys:
`, s.SidebarWidth)
	acts := s.Keys.Actions()
	for _, name := range slices.Sorted(maps.Keys(acts)) {
		keys := make([]string, len(acts[name].Keys()))
		for i, k := range acts[name].Keys() {
			keys[i] = strconv.Quote(k) // quoted: ? and [ mean something in YAML
		}
		fmt.Fprintf(&b, "  # %s: [%s]\n", name, strings.Join(keys, ", "))
	}
	return true, config.WriteAtomic(path, []byte(b.String()))
}
