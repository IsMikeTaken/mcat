// Package keys holds the key bindings: the defaults, the action names a config rebinds them by, and the
// rebinding itself.
package keys

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
)

// KeyMap holds every binding, grouped the way the key bar shows them.
type KeyMap struct {
	Global struct{ Quit, Find, NextMatch, PrevMatch, Back, Clear, Reload, Help, Edit, Theme, Lint, Render, Copy, Wide key.Binding }
	Read   struct{ Source, GoTo, Filter, Zoom, Forward, Mark, Marks, Open, QuickOpen, Search, Settings, Sidebar, Narrower, Wider key.Binding }
	Heads  struct{ Jump, Next, Prev key.Binding }
	Panes  struct{ Next, Prev, Files, Contents, Document key.Binding }
	Nav    struct{ Up, Down, PageUp, PageDown, Top, Bottom, Open, Collapse key.Binding }
	Links  struct{ Next, Prev, List key.Binding }
	Picker struct{ NextGroup, PrevGroup key.Binding } // only inside the theme picker
}

// keyLabels shortens key names in the key bar.
var keyLabels = map[string]string{"up": "↑", "down": "↓", "left": "←", "right": "→", " ": "space"}

func bind(desc string, keys ...string) key.Binding {
	labels := make([]string, len(keys))
	keys = slices.Clone(keys)
	for i, k := range keys {
		if k == " " { // config files (and mark v1) write space as " "; Bubble Tea v2 calls it "space"
			keys[i] = "space"
		}
		labels[i] = k
		if l, ok := keyLabels[k]; ok {
			labels[i] = l
		}
	}
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(strings.Join(labels, " "), desc))
}

// Display is a help entry for something that isn't a plain key press (a mouse action, a combined hint);
// its key can never be typed.
func Display(label, desc string) key.Binding {
	return key.NewBinding(key.WithKeys("display:"+label), key.WithHelp(label, desc))
}

// Relabel is b with a description that fits the context it's shown in, labelled by its first key.
func Relabel(b key.Binding, desc string) key.Binding {
	return key.NewBinding(key.WithKeys(b.Keys()...), key.WithHelp(First(b), desc))
}

// First is the first key label of b, for compact hints like "↑/↓".
func First(b key.Binding) string {
	k, _, _ := strings.Cut(b.Help().Key, " ")
	return k
}

// DefaultKeyMap is the bindings before the config rebinds any.
func DefaultKeyMap() KeyMap {
	var k KeyMap
	k.Panes.Next = bind("next pane", "tab")
	k.Panes.Prev = bind("prev pane", "shift+tab")
	k.Panes.Files = bind("files pane", "1")
	k.Panes.Contents = bind("contents pane", "2")
	k.Panes.Document = bind("document pane", "3")
	k.Nav.Up = bind("up", "up", "k")
	k.Nav.Down = bind("down", "down", "j")
	k.Nav.PageUp = bind("page up", "pgup", "b")
	k.Nav.PageDown = bind("page down", "pgdown", " ", "f")
	k.Nav.Top = bind("top", "home", "g")
	k.Nav.Bottom = bind("bottom", "end", "G")
	k.Nav.Open = bind("open", "enter", "right", "l")
	k.Nav.Collapse = bind("close folder", "left", "h")
	k.Links.Next = bind("next link", "]")
	k.Links.Prev = bind("prev link", "[")
	k.Links.List = bind("all links", "o")
	k.Heads.Jump = bind("jump to heading", "#")
	k.Heads.Next = bind("next heading", "}")
	k.Heads.Prev = bind("prev heading", "{")
	k.Global.Find = bind("find", "ctrl+f", "/")
	k.Global.NextMatch = bind("next match", "n")
	k.Global.PrevMatch = bind("prev match", "N")
	k.Global.Back = bind("back", "backspace")
	k.Global.Clear = bind("clear", "esc")
	k.Global.Reload = bind("reload config", "ctrl+r")
	k.Global.Quit = bind("quit", "q", "ctrl+c")
	k.Global.Help = bind("help", "?")
	k.Global.Edit = bind("edit", "e")
	k.Global.Theme = bind("theme", "t")
	k.Global.Lint = bind("lint", "L")
	k.Global.Render = bind("render anyway", "R")
	k.Global.Copy = bind("copy code", "y")
	k.Global.Wide = bind("full width", "w")
	k.Read.Source = bind("source view", "s")
	k.Read.GoTo = bind("go to line", ":")
	k.Read.Filter = bind("show matching lines", "&")
	k.Read.Zoom = bind("focus block", "z")
	k.Read.Forward = bind("forward", "ctrl+]")
	k.Read.Mark = bind("bookmark this place", "m")
	k.Read.Marks = bind("bookmarks", "M")
	k.Read.Open = bind("open a path", "ctrl+o")
	k.Read.QuickOpen = bind("quick open", "ctrl+p")
	k.Read.Search = bind("search the folder", "ctrl+s")
	k.Read.Settings = bind("settings for this file", "S")
	k.Read.Sidebar = bind("show or hide the sidebar", "ctrl+b")
	k.Read.Narrower = bind("narrower sidebar", "<")
	k.Read.Wider = bind("wider sidebar", ">")
	k.Picker.NextGroup = bind("next theme group", "right", "l", "tab")
	k.Picker.PrevGroup = bind("prev theme group", "left", "h", "shift+tab")
	return k
}

// Actions names every rebindable binding, as written in the config file.
func (k *KeyMap) Actions() map[string]*key.Binding {
	return map[string]*key.Binding{
		"quit": &k.Global.Quit, "find": &k.Global.Find, "next_match": &k.Global.NextMatch, "prev_match": &k.Global.PrevMatch,
		"back": &k.Global.Back, "clear": &k.Global.Clear, "reload": &k.Global.Reload,
		"help": &k.Global.Help, "edit": &k.Global.Edit, "theme": &k.Global.Theme, "lint": &k.Global.Lint, "render": &k.Global.Render, "copy_block": &k.Global.Copy, "toggle_width": &k.Global.Wide, "collapse": &k.Nav.Collapse,
		"next_pane": &k.Panes.Next, "prev_pane": &k.Panes.Prev,
		"focus_files": &k.Panes.Files, "focus_contents": &k.Panes.Contents, "focus_document": &k.Panes.Document,
		"up": &k.Nav.Up, "down": &k.Nav.Down, "page_up": &k.Nav.PageUp, "page_down": &k.Nav.PageDown,
		"top": &k.Nav.Top, "bottom": &k.Nav.Bottom, "open": &k.Nav.Open,
		"next_link": &k.Links.Next, "prev_link": &k.Links.Prev, "links": &k.Links.List,
		"headings": &k.Heads.Jump, "next_heading": &k.Heads.Next, "prev_heading": &k.Heads.Prev,
		"next_group": &k.Picker.NextGroup, "prev_group": &k.Picker.PrevGroup,
		"source": &k.Read.Source, "goto_line": &k.Read.GoTo, "filter_lines": &k.Read.Filter, "focus_block": &k.Read.Zoom,
		"forward": &k.Read.Forward, "bookmark": &k.Read.Mark, "bookmarks": &k.Read.Marks, "open_path": &k.Read.Open,
		"quick_open": &k.Read.QuickOpen, "search_folder": &k.Read.Search, "file_settings": &k.Read.Settings,
		"toggle_sidebar": &k.Read.Sidebar, "narrower_sidebar": &k.Read.Narrower, "wider_sidebar": &k.Read.Wider,
	}
}

// Rebind replaces the keys of the named actions, keeping each description. Unknown names come back as warnings.
func (k *KeyMap) Rebind(overrides map[string][]string) (warnings []string) {
	acts := k.Actions()
	for name, keys := range overrides {
		b, ok := acts[name]
		switch {
		case !ok:
			warnings = append(warnings, fmt.Sprintf("unknown key action %q", name))
		case len(keys) == 0:
			warnings = append(warnings, fmt.Sprintf("no keys given for %q", name))
		default:
			*b = bind(b.Help().Desc, keys...)
		}
	}
	return warnings
}
