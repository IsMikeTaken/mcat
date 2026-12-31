package ui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/keys"
	"github.com/IsMikeTaken/mcat/internal/theme"
)

func TestColorMath(t *testing.T) {
	for _, hex := range []string{"#d4a25a", "#000000", "#ffffff", "#4c9aff", "#808080", "#ff0000", "#0b0f1a"} {
		h, s, l := rgbToHSL(theme.RGBOf(hex))
		if got := theme.ToHex(theme.HSLToRGB(h, s, l)); got != hex {
			t.Errorf("%s -> hsl(%.1f %.2f %.2f) -> %s", hex, h, s, l, got)
		}
	}
	for _, c := range []struct {
		a, b string
		want float64
	}{{"#000000", "#ffffff", 21}, {"#ffffff", "#ffffff", 1}, {"#777777", "#ffffff", 4.48}} {
		if got := theme.Contrast(c.a, c.b); math.Abs(got-c.want) > 0.01 {
			t.Errorf("contrast(%s, %s) = %.2f, want %.2f", c.a, c.b, got, c.want)
		}
	}
	if r, g, b := theme.RGBOf("1"); r < 0.5 || g > 0.1 || b > 0.1 { // ANSI red in xterm's palette
		t.Errorf("ANSI 1: %.2f %.2f %.2f", r, g, b)
	}
}

func TestColorPicker(t *testing.T) {
	c := newColorPicker("accent", "#ff0000", "", []string{"#00ff00"}, "#000000", "the background")
	c.lines(60)
	c.key(kp("shift+right"))
	if h := c.h; math.Abs(h-10) > 0.01 || c.value() == "#ff0000" {
		t.Errorf("shift+right on hue: %.1f %s", h, c.value())
	}
	c.click(pickL, c.bw-1) // the right end of the lightness bar is white
	if c.value() != "#ffffff" {
		t.Errorf("click on lightness: %s", c.value())
	}
	c.key(kp("down")) // the click left the lightness slider chosen; next is the hex field
	c.hex.SetValue("")
	for _, r := range "#0000ff" {
		c.key(kp(string(r)))
	}
	if c.value() != "#0000ff" || math.Abs(c.h-240) > 0.01 {
		t.Errorf("typed hex: %s, hue %.1f", c.value(), c.h)
	}
	c.key(kp("down")) // swatches
	c.key(kp("right"))
	if done, keep, _ := c.key(kp("enter")); !done || !keep || c.value() != "#00ff00" {
		t.Errorf("swatch and enter: %v %v %s", done, keep, c.value())
	}
	if done, keep, _ := c.key(kp("esc")); !done || keep {
		t.Error("esc should close without keeping")
	}
}

// editorAt opens the config editor on a fresh folder with a global config, sized and rendered.
func editorAt(t *testing.T, global string) (*configModel, string) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"global.yaml": global})
	files := []string{filepath.Join(dir, "global.yaml"), filepath.Join(dir, ".mcat.yaml")}
	s, w := config.Load(files...)
	if len(w) != 0 {
		t.Fatal(w)
	}
	c := newConfigModel(files[1], files, s)
	if err := c.startPreview(filepath.Join(dir, ".preview")); err != nil {
		t.Fatal(err)
	}
	feed(c, tea.WindowSizeMsg{Width: 150, Height: 42})
	return c, files[1]
}

// feed sends msg and runs the commands it starts, and theirs, as Bubble Tea would, a few rounds deep:
// renders land, timers fire at once, cursor blinks are dropped.
func feed(c *configModel, msg tea.Msg) {
	queue := []tea.Msg{msg}
	for round := 0; len(queue) > 0 && round < 40; round++ {
		m := queue[0]
		queue = queue[1:]
		_, cmd := c.Update(m)
		for _, out := range runAll(cmd) {
			if out != nil && !strings.Contains(strings.ToLower(fmt.Sprintf("%T", out)), "blink") {
				queue = append(queue, out)
			}
		}
	}
}

func (c *configModel) at(id string) {
	c.cur = slices.IndexFunc(c.rows, func(r row) bool { return r.id == id })
}

func TestConfigEditor(t *testing.T) {
	c, local := editorAt(t, "theme:\n  name: ember\n")
	if c.preview.doc == nil || !strings.Contains(c.view(), "Sample document") || !strings.Contains(c.view(), "live preview") {
		t.Fatalf("the preview didn't render:\n%s", c.view())
	}
	if !c.advanced {
		t.Error("ember has its own design: the editor should start on its tokens")
	}
	before := c.preview.view()

	// pick a new accent: the preview and the styles follow at once
	c.at("token:accent")
	feed(c, kp("enter"))
	if c.picker == nil {
		t.Fatal("enter on a colour should open the picker")
	}
	feed(c, kp("shift+right"))
	feed(c, kp("enter"))
	accent := c.tokens["accent"]
	if accent == "" || accent == emberTokens.Accent || c.picker != nil {
		t.Fatalf("accent after picking: %q", accent)
	}
	if c.preview.view() == before {
		t.Error("the preview didn't change with the accent")
	}

	// a key binding, a reserved one refused
	c.at("key:quit")
	feed(c, kp("enter"))
	feed(c, kp("ctrl+z"))
	if !strings.Contains(c.msg, "can't be bound") || c.changed(c.rows[c.cur]) {
		t.Errorf("ctrl+z: %q", c.msg)
	}
	feed(c, kp("enter"))
	feed(c, kp("x"))
	if got := c.keysOf("quit"); len(got) != 1 || got[0] != "x" {
		t.Errorf("quit bound to %v", got)
	}

	// layout
	c.at("sidebar")
	feed(c, kp("shift+right"))

	// save: only what changed, into the local file; the viewer then reads it
	feed(c, kp("ctrl+s"))
	if !strings.Contains(c.msg, "saved") || len(c.changes()) != 0 {
		t.Fatalf("save: %q, still %d changes", c.msg, len(c.changes()))
	}
	s, w := config.Load(c.files...)
	if len(w) != 0 || s.ThemeName != "my-ember" || s.Theme.Resolved().Accent != accent || s.Theme.Resolved().H1 != emberTokens.H1 ||
		s.SidebarWidth != 34 || keys.First(s.Keys.Global.Quit) != "x" {
		t.Errorf("after save: %v theme=%s accent=%s width=%d", w, s.ThemeName, s.Theme.Resolved().Accent, s.SidebarWidth)
	}
	b, _ := os.ReadFile(local)
	if strings.Contains(string(b), "h1:") || strings.Contains(string(b), "max_width") || strings.Contains(string(b), "themes:") {
		t.Errorf("unchanged settings, or the theme, were written to the config:\n%s", b)
	}
	if th, err := os.ReadFile(filepath.Join(config.ThemesDir(c.files), "my-ember.yaml")); err != nil || !strings.Contains(string(th), "from: ember") ||
		!strings.Contains(string(th), "accent: '"+accent+"'") && !strings.Contains(string(th), `accent: "`+accent+`"`) {
		t.Errorf("the theme wasn't saved to its own file: %v\n%s", err, th)
	}

	// quitting with changes asks first
	c.at("maxw")
	feed(c, kp("right"))
	if _, quit := c.key(kp("esc")); quit || c.confirm == nil {
		t.Error("esc with unsaved changes should ask")
	}
	for _, size := range [][2]int{{40, 10}, {100, 30}} {
		feed(c, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		if view := c.view(); !strings.Contains(view, "Discard") || !strings.Contains(view, "Save changes") {
			t.Fatalf("confirmation missing at %v: %s", size, view)
		}
	}
	feed(c, kp("right"))
	if c.confirm.GetValue().(bool) {
		t.Fatal("right should select Discard")
	}
	feed(c, kp("esc"))
	if c.confirm != nil || len(c.changes()) == 0 {
		t.Fatal("cancel should return to the unsaved edit")
	}
	feed(c, kp("esc"))
	if _, quit := c.key(kp("d")); !quit {
		t.Error("d should discard and quit")
	}
}

func TestEditorRefusesBuiltInNames(t *testing.T) {
	c, _ := editorAt(t, "")
	c.name = "orchid"
	c.at("token:accent")
	c.setColor("token:accent", "#123456")
	if err := c.save(); err == nil || !strings.Contains(err.Error(), "built in") {
		t.Errorf("saving over a built-in theme: %v", err)
	}
	c.name = "Not OK!"
	if err := c.save(); err == nil {
		t.Error("a bad theme name should be refused")
	}
}

// An editor closed with unsaved changes leaves a draft; the next one offers it back.
func TestEditorDraft(t *testing.T) {
	c, _ := editorAt(t, "")
	draft := filepath.Join(t.TempDir(), ".config.yaml")
	c.draft = draft
	c.at("sidebar")
	feed(c, kp("shift+right"))
	c.at("token:accent")
	c.setColor("token:accent", "#123456")
	feed(c, kp("down")) // any message keeps the draft up to date
	if _, err := os.Stat(draft); err != nil {
		t.Fatalf("no draft while there are unsaved changes: %v", err)
	}

	// the editor is gone without saving; the next one finds the draft and restores it
	found, err := findDraft(draft)
	if err != nil || found == nil {
		t.Fatalf("findDraft: %v %v", found, err)
	}
	c2, _ := editorAt(t, "")
	c2.path, c2.files = c.path, c.files
	c2.draft, c2.found = draft, found
	if !strings.Contains(c2.footerMsg(), "restore") {
		t.Errorf("the draft isn't offered: %q", c2.footerMsg())
	}
	feed(c2, kp("r"))
	if c2.found != nil || c2.sidebar != 34 || c2.tokens["accent"] != "#123456" || len(c2.changes()) == 0 {
		t.Fatalf("restored: sidebar %d accent %q", c2.sidebar, c2.tokens["accent"])
	}
	feed(c2, kp("ctrl+s"))
	if _, err := os.Stat(draft); err == nil {
		t.Error("saving should remove the draft")
	}

	// discarding removes it too
	os.WriteFile(draft, []byte("path: x\nfrom: ember\n"), 0o644)
	c3, _ := editorAt(t, "")
	c3.draft, c3.found = draft, &draftFile{Path: "x", From: "ember"}
	feed(c3, kp("d"))
	if _, err := os.Stat(draft); err == nil || c3.found != nil {
		t.Error("d should discard the draft")
	}

	// a draft that can't be read is reported, not restored
	os.WriteFile(draft, []byte("not: [a draft"), 0o644)
	if d, err := findDraft(draft); err == nil || d != nil {
		t.Errorf("a broken draft: %v %v", d, err)
	}
	if d, err := findDraft(filepath.Join(t.TempDir(), "none.yaml")); err != nil || d != nil {
		t.Errorf("no draft: %v %v", d, err)
	}
}

// enter on "based on" opens a theme popup; the preview follows the cursor, esc goes back, enter keeps.
func TestEditorThemePopup(t *testing.T) {
	c, _ := editorAt(t, "theme:\n  name: ember\n")
	c.at("from")
	feed(c, kp("enter"))
	if !c.choosing || !strings.Contains(ansi.Strip(c.view()), "Based on · dark") {
		t.Fatalf("no popup:\n%s", ansi.Strip(c.view()))
	}
	before := c.preview.view()
	feed(c, kp("down"))
	if c.from == "ember" || c.preview.view() == before {
		t.Errorf("the draft should follow the popup's cursor: from=%s", c.from)
	}
	feed(c, kp("esc"))
	if c.choosing || c.from != "ember" || len(c.changes()) != 0 {
		t.Errorf("esc should go back to ember: from=%s, %d changes", c.from, len(c.changes()))
	}
	feed(c, kp("enter"))
	feed(c, kp("right")) // the light group
	feed(c, kp("down"))
	got := c.from
	feed(c, kp("enter"))
	if c.choosing || !theme.Builtin[got].IsLight() || c.from != got {
		t.Errorf("enter should keep a light theme: %s (%s)", c.from, got)
	}
}

// A config naming a missing theme: the editor asks in its footer, and y removes it from the file.
func TestEditorMissingTheme(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"global.yaml": "theme:\n  name: folio\n"})
	files := []string{filepath.Join(dir, "global.yaml"), filepath.Join(dir, ".mcat.yaml")}
	s, _ := config.Load(files...)
	c := newConfigModel(files[0], files, s)
	if err := c.startPreview(filepath.Join(dir, ".preview")); err != nil {
		t.Fatal(err)
	}
	feed(c, tea.WindowSizeMsg{Width: 150, Height: 42})
	if !strings.Contains(ansi.Strip(c.view()), "missing themes: theme.name: folio") || len(c.preview.orphans) != 0 {
		t.Fatalf("no question, or the preview asks too:\n%s", ansi.Strip(c.view()))
	}
	feed(c, kp("y"))
	if b, _ := os.ReadFile(files[0]); len(c.orphans) != 0 || strings.Contains(string(b), "folio") || !strings.Contains(c.msg, "removed 1") {
		t.Errorf("y should remove it: %q\n%s", c.msg, b)
	}
}

// A draft the editor refuses is set aside as .bad rather than deleted, and a colour name it doesn't know
// (a hand-edited draft) is dropped rather than crashing the preview.
func TestEditorDraftRefused(t *testing.T) {
	draft := filepath.Join(t.TempDir(), ".config.yaml")
	os.WriteFile(draft, []byte("path: x\nfrom: nosuchtheme\n"), 0o644)
	c, _ := editorAt(t, "")
	c.draft, c.found = draft, &draftFile{Path: "x", From: "nosuchtheme"}
	feed(c, kp("r"))
	if _, err := os.Stat(draft + ".bad"); err != nil || !strings.Contains(c.msg, ".bad") {
		t.Errorf("refused draft not kept: %v %q", err, c.msg)
	}
	c2, _ := editorAt(t, "")
	c2.found = &draftFile{Path: c2.path, From: "ember", Colors: map[string]string{"nosuch": "#123456", "accent": "#123456"}}
	feed(c2, kp("r"))
	c2.theme()
	if _, ok := c2.colors["nosuch"]; ok || c2.colors["accent"] != "#123456" {
		t.Errorf("colours after restore: %v", c2.colors)
	}
}

func TestEditorDraftStaysWithConfig(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	original := newConfigModel(filepath.Join(a, config.Local), nil, config.Defaults())
	original.sidebar = 37
	draft := original.snapshot()
	first, _ := editorFiles(original.path)
	second, _ := editorFiles(filepath.Join(b, config.Local))
	if first == "" || first == second {
		t.Fatal("projects share a draft path")
	}
	other := newConfigModel(filepath.Join(b, config.Local), nil, config.Defaults())
	if err := other.restore(&draft); err == nil {
		t.Fatal("settings editor accepted a draft for a different project")
	}
	same := newConfigModel(filepath.Join(a, config.Local), nil, config.Defaults())
	if err := same.restore(&draft); err != nil || same.sidebar != 37 {
		t.Fatalf("original project did not recover its draft: width %d, error %v", same.sidebar, err)
	}
}

func TestInvalidSettingsSaveLeavesFilesIntact(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, config.Local)
	const original = "layout: bad\n"
	write(t, dir, map[string]string{config.Local: original})
	c := newConfigModel(local, []string{local}, config.Defaults())
	c.draft = filepath.Join(dir, "draft.yaml")
	c.colors["accent"] = "#123456"
	c.sidebar++
	c.keepDraft()
	if err := c.save(); err == nil {
		t.Fatal("settings save should reject invalid layout")
	}
	themeFile := filepath.Join(config.ThemesDir(c.files), c.name+".yaml")
	if _, err := os.Stat(themeFile); !os.IsNotExist(err) {
		t.Errorf("failed save changed the theme file: %v", err)
	}
	if b, err := os.ReadFile(local); err != nil || string(b) != original {
		t.Errorf("failed save changed config to %q: %v", b, err)
	}
	if _, err := os.Stat(c.draft); err != nil {
		t.Errorf("failed save lost the draft: %v", err)
	}
}

func TestSettingsSaveRollsBackAfterWriteFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("the failure requires a directory the current user cannot write")
	}
	if runtime.GOOS == "windows" {
		t.Skip("chmod 0500 does not prevent directory writes on Windows")
	}
	globalDir, localDir := t.TempDir(), t.TempDir()
	global := filepath.Join(globalDir, "config.yaml")
	local := filepath.Join(localDir, config.Local)
	original := "layout: {sidebar_width: 24}\n"
	write(t, localDir, map[string]string{config.Local: original})
	if err := os.Chmod(localDir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(localDir, 0700) })
	c := newConfigModel(local, []string{global, local}, config.Defaults())
	c.colors["accent"] = "#123456"
	c.sidebar++
	if err := c.save(); err == nil {
		t.Fatal("save succeeded with an unwritable config directory")
	}
	themeFile := filepath.Join(config.ThemesDir(c.files), c.name+".yaml")
	if _, err := os.Stat(themeFile); !os.IsNotExist(err) {
		t.Errorf("failed replacement left the earlier theme write in place: %v", err)
	}
}

func TestSettingsSaveFindsNewThemeInSymlinkedFolder(t *testing.T) {
	dir, themes := t.TempDir(), t.TempDir()
	local := filepath.Join(dir, config.Local)
	write(t, dir, map[string]string{config.Local: "layout: {sidebar_width: 24}\n"})
	if err := os.Symlink(themes, filepath.Join(dir, "themes")); err != nil {
		t.Fatal(err)
	}
	c := newConfigModel(local, []string{local}, config.Defaults())
	c.colors["accent"] = "#123456"
	c.use = true
	if err := c.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(themes, c.name+".yaml")); err != nil {
		t.Errorf("theme was not written to the linked folder: %v", err)
	}
}

func TestCompactSettingsPreviewKeepsField(t *testing.T) {
	c, _ := editorAt(t, "theme:\n  name: ember\n")
	c.at("sidebar")
	feed(c, tea.WindowSizeMsg{Width: 48, Height: 16})
	feed(c, kp("v"))
	selected := c.cur
	feed(c, kp("down"))
	feed(c, kp("enter"))
	if !c.compactPreview() || c.field != nil || c.cur != selected {
		t.Fatal("preview handled a hidden form action")
	}
	feed(c, kp("esc"))
	if c.compactPreview() {
		t.Fatal("escape did not restore form")
	}
	feed(c, kp("a"))
	if c.rows[c.cur].id != "sidebar" {
		t.Fatal("changing token mode lost the selected setting")
	}
}

func TestSettingsFieldResizeAndCancel(t *testing.T) {
	c, _ := editorAt(t, "theme:\n  name: ember\n")
	c.at("sidebar")
	before := c.sidebar
	feed(c, kp("enter"))
	feed(c, tea.PasteMsg{Content: "999"})
	feed(c, kp("enter"))
	if c.field == nil || c.sidebar != before || !strings.Contains(c.msg, "16–80") {
		t.Fatal("invalid width escaped its staged field")
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 40, Height: 12}, {Width: 80, Height: 24}, {Width: 120, Height: 40}} {
		feed(c, size)
		lines := strings.Split(c.view(), "\n")
		if len(lines) != size.Height {
			t.Fatalf("height %d at %+v", len(lines), size)
		}
		for i, line := range lines {
			if w := ansi.StringWidth(line); w != size.Width {
				t.Fatalf("row %d width %d at %+v", i, w, size)
			}
		}
	}
	feed(c, kp("esc"))
	if c.field != nil || c.sidebar != before {
		t.Fatal("cancel changed saved width")
	}
}
