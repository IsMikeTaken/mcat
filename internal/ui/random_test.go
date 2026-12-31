package ui

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/config"
)

var (
	randomKeys = strings.Fields(`1 2 3 tab down down down up pgdown pgup enter enter right left backspace esc esc / o t L ? y s z : & m M
		ctrl+p ctrl+o ctrl+s ctrl+] S w [ ] n N } { j k g G h l f b # ' q R ctrl+r e d a v p x r u 5 c delete < > \ = - + ctrl+b ctrl+e`)
	randomSizes = [][2]int{{120, 40}, {80, 24}, {60, 20}, {170, 50}, {45, 12}, {30, 8}}
)

// randomInput is a key, a mouse event or something else a terminal can send to a w × h screen.
func randomInput(r *rand.Rand, w, h int) tea.Msg {
	mouse := tea.Mouse{X: r.IntN(w), Y: r.IntN(h), Button: tea.MouseLeft}
	switch n := r.IntN(100); {
	case n < 60:
		return kp(randomKeys[r.IntN(len(randomKeys))])
	case n < 72:
		return tea.MouseClickMsg(mouse)
	case n < 78:
		return tea.MouseReleaseMsg(mouse)
	case n < 84:
		return tea.MouseMotionMsg(mouse)
	case n < 93:
		mouse.Button = []tea.MouseButton{tea.MouseWheelUp, tea.MouseWheelDown, tea.MouseWheelLeft, tea.MouseWheelRight}[r.IntN(4)]
		return tea.MouseWheelMsg(mouse)
	case n < 95:
		return tea.PasteMsg{Content: "e"}
	case n < 97:
		return tea.ColorProfileMsg{Profile: []colorprofile.Profile{colorprofile.TrueColor, colorprofile.ANSI, colorprofile.ASCII}[r.IntN(3)]}
	}
	size := randomSizes[r.IntN(len(randomSizes))]
	return tea.WindowSizeMsg{Width: size[0], Height: size[1]}
}

// Whatever is typed or clicked, and whatever the size, the viewer and the settings editor don't crash and
// keep to the screen. A failure names its seed and step, which bring it back.
func TestRandomInput(t *testing.T) {
	defer func(f func(string) tea.Cmd, c func(string) tea.Cmd) { openFile, copyText = f, c }(openFile, copyText)
	nothing := func(string) tea.Cmd { return nil }
	openFile, copyText = nothing, nothing
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"a.md": sample, "sub/other.md": "# Other\n\n| a | b |\n| --- | --- |\n| 1 | " + strings.Repeat("long ", 40) + "|\n",
		"b.json": `{"a":{"b":[1,2,3]},"c":"` + strings.Repeat("x", 200) + `"}`, "c.csv": "name,qty\ntea,2\ncoffee,10\n",
		"d.log": "INFO up\nERROR down\n", "e.diff": "--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n", "f.go": "package p\n\nfunc F() {}\n", "g.bin": "\x00",
	})
	t.Setenv("MCAT_CONFIG", filepath.Join(dir, "config.yaml"))
	for seed := range uint64(16) {
		r := rand.New(rand.NewPCG(seed, 0))
		var screen func() string
		var update func(tea.Msg)
		if seed%4 == 3 {
			c := newConfigModel(filepath.Join(dir, ".mcat.yaml"), config.Files(), config.Defaults())
			if err := c.startPreview(filepath.Join(dir, "sample")); err != nil {
				t.Fatal(err)
			}
			screen, update = c.view, func(msg tea.Msg) { c.Update(msg); settle(c.preview) }
		} else {
			cfg := config.Defaults()
			cfg.Sidebar = []string{"left", "right", "tabs"}[seed%4]
			files := discover(dir)
			m := newModel(dir, files, filepath.Join(dir, files[r.IntN(len(files))]), cfg)
			screen, update = m.view, func(msg tea.Msg) { send(m, msg) }
		}
		w, h := 100, 30
		update(tea.WindowSizeMsg{Width: w, Height: h})
		for step := range 250 {
			msg := randomInput(r, w, h)
			if size, ok := msg.(tea.WindowSizeMsg); ok {
				w, h = size.Width, size.Height
			}
			update(msg)
			if problem := offScreen(screen(), w, h); problem != "" {
				t.Fatalf("seed %d, step %d, after %T %v at %d × %d: %s", seed, step, msg, msg, w, h, problem)
			}
		}
	}
}

// offScreen says what doesn't fit a w × h screen, "" when all of it does.
func offScreen(screen string, w, h int) string {
	rows := strings.Split(screen, "\n")
	if len(rows) > h { // fewer is fine: "too small" is one line
		return fmt.Sprintf("%d rows", len(rows))
	}
	for i, row := range rows {
		if n := ansi.StringWidth(row); n > w {
			return fmt.Sprintf("row %d is %d wide: %q", i, n, ansi.Strip(row))
		}
	}
	return ""
}
