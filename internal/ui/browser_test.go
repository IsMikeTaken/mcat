package ui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/config"
)

func TestWebLink(t *testing.T) {
	for target, want := range map[string]bool{
		"https://example.com/a?b#c": true, "http://example.com": true, "HTTPS://Example.com": true,
		"mailto:me@example.com": true,
		"file:///etc/passwd":    false, "javascript:alert(1)": false, "ftp://example.com": false,
		"https://": false, "mailto:": false, "other.md": false, "-flag": false,
	} {
		if got := webLink(target); got != want {
			t.Errorf("webLink(%q) = %v, want %v", target, got, want)
		}
	}
}

// fakeBrowsers puts executables with these names on a fresh PATH. Each writes its arguments to a file
// next to it, so a test can see how it was called.
func fakeBrowsers(t *testing.T, names ...string) string {
	dir := t.TempDir()
	for _, n := range names {
		script := "#!/bin/sh\necho \"$@\" > \"" + filepath.Join(dir, n+".args") + "\"\n"
		if err := os.WriteFile(filepath.Join(dir, n), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	return dir
}

func TestBrowserCmd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("browser selection uses rundll32 on Windows")
	}
	fallback := "xdg-open"
	if runtime.GOOS == "darwin" {
		fallback = "open"
	}
	fakeBrowsers(t, "firefox", "w3m", fallback)
	const link = "https://example.com"
	for browser, want := range map[string]string{
		"firefox":                    "firefox " + link,
		"firefox --new-tab %s":       "firefox --new-tab " + link,
		"firefox --url=%s --private": "firefox --url=" + link + " --private",
		"not-installed:firefox":      "firefox " + link, // the first installed entry wins
		"":                           fallback + " " + link,
		"not-installed":              fallback + " " + link,
	} {
		t.Setenv("BROWSER", browser)
		c, terminal, err := browserCmd(link)
		if err != nil || terminal || filepath.Base(c.Args[0])+" "+strings.Join(c.Args[1:], " ") != want {
			t.Errorf("BROWSER=%q: %v %v %v, want %q", browser, c, terminal, err, want)
		}
	}
	t.Setenv("BROWSER", "w3m")
	if _, terminal, _ := browserCmd(link); !terminal {
		t.Error("w3m runs in the terminal")
	}
	if runtime.GOOS == "linux" {
		fakeBrowsers(t) // nothing installed at all
		t.Setenv("BROWSER", "")
		if _, _, err := browserCmd(link); err == nil {
			t.Error("with no browser anywhere, say so")
		}
	}
}

// A graphical browser is started alongside mark and gets the link.
func TestOpenURLStartsBrowser(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell script in fakeBrowsers")
	}
	dir := fakeBrowsers(t, "firefox")
	t.Setenv("BROWSER", "firefox")
	msg := openURL("https://example.com/x")().(BrowserOpenedMsg)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	for range 50 { // the browser runs on its own; give it a moment
		if b, err := os.ReadFile(filepath.Join(dir, "firefox.args")); err == nil {
			if got := strings.TrimSpace(string(b)); got != "https://example.com/x" {
				t.Errorf("browser got %q", got)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the browser was never started")
}

func TestFollowWebLink(t *testing.T) {
	var opened []string
	defer func(f func(string) tea.Cmd) { openURL = f }(openURL)
	openURL = func(target string) tea.Cmd { opened = append(opened, target); return nil }

	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# A\n\n[site](https://example.com) [file](file:///etc/passwd) [mail](mailto:me@example.com)\n"})
	m := newModel("", nil, filepath.Join(dir, "a.md"), config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m.follow("https://example.com")
	if len(opened) != 1 || !strings.Contains(m.msg, "opening https://example.com") {
		t.Errorf("web link: opened %v, msg %q", opened, m.msg)
	}
	m.follow("file:///etc/passwd")
	if len(opened) != 1 || !strings.Contains(m.msg, "won't open") {
		t.Errorf("file link must not open: opened %v, msg %q", opened, m.msg)
	}
	m.follow("mailto:me@example.com")
	if len(opened) != 2 {
		t.Errorf("mail link: opened %v", opened)
	}
	send(m, BrowserOpenedMsg{url: "https://example.com"})
	if m.msg != "opened https://example.com" {
		t.Errorf("after opening: %q", m.msg)
	}
	send(m, BrowserOpenedMsg{url: "https://example.com", err: errors.New("no browser found: set $BROWSER")})
	if !strings.Contains(m.msg, "browser: no browser found") {
		t.Errorf("after failing: %q", m.msg)
	}
}
