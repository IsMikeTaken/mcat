package ui

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/doc"
)

const sample = "# Title\n\nIntro with [the other](other.md) file.\n\n## Sub `x` **b**\n\nJump [up](#title) or visit <https://x.com>.\n\n```mermaid\ngraph LR\nA --> B\n```\n\n```go\nx := 1\n```\n"

func write(t *testing.T, dir string, files map[string]string) {
	for name, body := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDiscover(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"a.md":              "",
		"b.txt":             "",
		"c.pdf":             "",
		"d.go":              "package main\n",
		".hidden/d.md":      "",
		"node_modules/x.md": "",
		"obj/generated.cs":  "",
		"bin/output.json":   "",
		"TestResults/r.xml": "",
		"sub/e.MARKDOWN":    "",
		"a/z.md":            "",
	})
	if got, want := discover(dir), []string{"a.md", "b.txt", "c.pdf", "d.go", filepath.Join("a", "z.md"), filepath.Join("sub", "e.MARKDOWN")}; !reflect.DeepEqual(got, want) {
		t.Errorf("discover = %v, want %v", got, want)
	}
}

func press(m *model, keys ...string) {
	for _, k := range keys {
		send(m, kp(k))
	}
}

// kp is a key press as Bubble Tea v2 sends it: a named key, ctrl+<letter>, or typed text.
func kp(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	}
	if c, ok := strings.CutPrefix(s, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: rune(c[0]), Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

func (m *model) layoutSideW() int { f, _, _ := m.layout(); return f.w }

func discoverIn(t *testing.T, dir string) []string {
	var out []string
	for _, f := range discover(dir) {
		out = append(out, filepath.Join(dir, f))
	}
	return out
}

// send delivers msgs to the model as the Bubble Tea runtime would, finishing any file loads they start.
func send(m *model, msgs ...tea.Msg) {
	for _, msg := range msgs {
		m.Update(msg)
		settle(m)
	}
}

// settle runs the model's pending file loads to the end, as the Bubble Tea runtime would in the background.
func settle(m *model) {
	for m.fg != nil {
		m.Update(m.fg.run())
	}
	if m.findJob != nil {
		m.Update(m.findJob.run())
	}
	if m.lintJob != nil {
		m.Update(m.lintJob.run())
	}
}

// loadAt renders path at width with the current theme.
func loadAt(path string, width int, full bool) (*doc.Doc, error) {
	return doc.Load(context.Background(), path, optsNow(width, full))
}

// optsNow is the options for a render at width with the current theme and limit.
func optsNow(width int, full bool) doc.Opts {
	return doc.Opts{Width: width, Full: full, Limit: doc.RenderLimit, Styles: styles}
}
