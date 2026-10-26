package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// FileModifiedMsg arrives when the editor exits, so the file is read and rendered again.
type FileModifiedMsg struct {
	path string
	err  error
}

// editorCmd uses $VISUAL, then $EDITOR (either may carry flags, like "code -w"), then the first of nano, vim, vi.
// With a line above 0 it opens there, for editors whose way of doing that is known.
func editorCmd(path string, line int) (*exec.Cmd, error) {
	for _, v := range []string{os.Getenv("VISUAL"), os.Getenv("EDITOR")} {
		if f := strings.Fields(v); len(f) > 0 {
			return exec.Command(f[0], append(f[1:], fileArgs(f[0], path, line)...)...), nil
		}
	}
	for _, e := range []string{"nano", "vim", "vi"} {
		if p, err := exec.LookPath(e); err == nil {
			return exec.Command(p, fileArgs(e, path, line)...), nil
		}
	}
	return nil, errors.New("no editor found: set $EDITOR")
}

func fileArgs(editor, path string, line int) []string {
	if line < 1 {
		return []string{path}
	}
	switch filepath.Base(editor) {
	case "vi", "vim", "nvim", "nano", "emacs", "emacsclient", "hx", "helix", "micro", "kak":
		return []string{fmt.Sprintf("+%d", line), path}
	case "code", "codium", "code-insiders", "cursor":
		return []string{"--goto", fmt.Sprintf("%s:%d", path, line)}
	case "subl", "zed":
		return []string{fmt.Sprintf("%s:%d", path, line)}
	}
	return []string{path}
}

// edit hands the terminal to the editor; Bubble Tea suspends the UI until it exits.
func edit(path string, line int) tea.Cmd {
	c, err := editorCmd(path, line)
	if err != nil {
		return func() tea.Msg { return FileModifiedMsg{path, err} }
	}
	return tea.ExecProcess(c, func(err error) tea.Msg { return FileModifiedMsg{path, err} })
}
