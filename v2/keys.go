package main

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
)

// KeyMap holds every binding, grouped the way the key bar shows them.
type KeyMap struct {
	Global struct{ Quit, Find, NextMatch, PrevMatch, Back, Clear, Reload, Help, Edit, Theme, Lint, Render, Copy, Wide key.Binding }
	Heads  struct{ Jump, Next, Prev key.Binding }
	Panes  struct{ Next, Prev, Files, Contents, Document key.Binding }
	Nav    struct{ Up, Down, PageUp, PageDown, Top, Bottom, Open, Collapse key.Binding }
	Links  struct{ Next, Prev, List key.Binding }
	Picker struct{ NextGroup, PrevGroup key.Binding } // only inside the theme picker
	Mouse  struct{ Wheel, Drag, Click key.Binding }   // shown in help only, handled as mouse events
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

// display is a help entry for something that isn't a plain key press (a mouse action, a combined hint);
// its key can never be typed.
func display(label, desc string) key.Binding {
	return key.NewBinding(key.WithKeys("display:"+label), key.WithHelp(label, desc))
}

// relabel is b with a description that fits the context it's shown in, labelled by its first key.
func relabel(b key.Binding, desc string) key.Binding {
	return key.NewBinding(key.WithKeys(b.Keys()...), key.WithHelp(first(b), desc))
}

// first is the first key label of b, for compact hints like "↑/↓".
func first(b key.Binding) string {
	k, _, _ := strings.Cut(b.Help().Key, " ")
	return k
}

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
	k.Picker.NextGroup = bind("next theme group", "right", "l", "tab")
	k.Picker.PrevGroup = bind("prev theme group", "left", "h", "shift+tab")
	k.Mouse.Wheel = display("wheel", "scroll")
	k.Mouse.Drag = display("drag", "select+copy")
	k.Mouse.Click = display("click", "follow link")
	return k
}

// actions names every rebindable binding, as written in the config file.
func (k *KeyMap) actions() map[string]*key.Binding {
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
	}
}

// Rebind replaces the keys of the named actions, keeping each description. Unknown names come back as warnings.
func (k *KeyMap) Rebind(overrides map[string][]string) (warnings []string) {
	acts := k.actions()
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
