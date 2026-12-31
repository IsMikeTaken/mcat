package ui

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// BrowserOpenedMsg reports how handing a link to the browser went.
type BrowserOpenedMsg struct {
	url string
	err error
}

// terminalBrowsers run inside the terminal, so mcat hands the terminal over to them, as to the editor.
var terminalBrowsers = []string{"w3m", "lynx", "links", "elinks", "browsh", "carbonyl"}

// webLink reports whether a link may go to the browser. Links come from the document, so only web
// pages and mail addresses are opened; files and every other scheme are refused.
func webLink(target string) bool {
	u, err := url.Parse(target)
	switch {
	case err != nil:
		return false
	case u.Scheme == "http" || u.Scheme == "https":
		return u.Host != ""
	case u.Scheme == "mailto":
		return u.Opaque != ""
	}
	return false
}

// browserCmd is the command that opens target: the first $BROWSER entry that is installed (entries are
// separated like PATH, and a "%s" in one is replaced by the link), else the system's default browser.
// terminal reports a browser that runs in the terminal.
func browserCmd(target string) (c *exec.Cmd, terminal bool, err error) {
	for _, b := range filepath.SplitList(os.Getenv("BROWSER")) {
		f := strings.Fields(b)
		if len(f) == 0 {
			continue
		}
		if _, err := exec.LookPath(f[0]); err != nil {
			continue
		}
		args, placed := slices.Clone(f[1:]), false
		for i, a := range args {
			if strings.Contains(a, "%s") {
				args[i], placed = strings.ReplaceAll(a, "%s", target), true
			}
		}
		if !placed {
			args = append(args, target)
		}
		return exec.Command(f[0], args...), slices.Contains(terminalBrowsers, filepath.Base(f[0])), nil
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", target), false, nil
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", target), false, nil
	}
	if _, err := exec.LookPath("xdg-open"); err != nil {
		return nil, false, errors.New("no browser found: set $BROWSER")
	}
	return exec.Command("xdg-open", target), false, nil
}

// openURL opens target in the browser; tests swap it out.
var openURL = func(target string) tea.Cmd {
	c, terminal, err := browserCmd(target)
	switch {
	case err != nil:
		return func() tea.Msg { return BrowserOpenedMsg{target, err} }
	case terminal:
		return tea.ExecProcess(c, func(err error) tea.Msg { return BrowserOpenedMsg{target, err} })
	}
	return func() tea.Msg {
		// a graphical browser runs alongside mcat; its output goes nowhere, so it can't spoil the screen
		if err := c.Start(); err != nil {
			return BrowserOpenedMsg{target, err}
		}
		go func() { _ = c.Wait() }() // xdg-open and open return once the browser has the link
		return BrowserOpenedMsg{target, nil}
	}
}
