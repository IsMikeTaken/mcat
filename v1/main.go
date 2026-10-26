// mark: terminal markdown viewer. `mark [file|directory]`, defaulting to the current directory.
package main

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mark/internal/config"
	"mark/internal/doc"
	"mark/internal/history"
)

// version is the release, shown by --version. A var so a build can set it: -ldflags "-X main.version=…".
var version = "1.0.0-beta6"

const usage = `usage: mark [file.md | directory]
       mark -c, --config [-g, --global]   write a starter config (./.mark.yaml, or the global one) and open it
       mark -v, --version                 print the version`

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format+"\n\n"+usage+"\n\nmark --help explains more.\n", a...)
	os.Exit(1)
}

// discover lists supported files under root (relative paths), skipping hidden and dependency folders.
func discover(root string) []string {
	var out []string
	filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries are skipped, not fatal
		}
		if e.IsDir() {
			if p != root && (strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" || e.Name() == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if doc.Supported(p) {
			rel, _ := filepath.Rel(root, p)
			out = append(out, rel)
		}
		return nil
	})
	// top-level files first, so `mark docs` opens docs/index.md rather than something nested
	slices.SortStableFunc(out, func(a, b string) int {
		return cmp.Compare(strings.Count(a, string(filepath.Separator)), strings.Count(b, string(filepath.Separator)))
	})
	return out
}

// setUpConfig is --config: a starter file at the target, then the target in your editor.
func setUpConfig(global bool, cfg config.Settings) {
	path := config.Local
	if global {
		path = config.Path()
	}
	created, err := scaffold(path, cfg)
	if err != nil {
		fail("mark: can't write %s: %v.", path, err)
	}
	if created {
		fmt.Println("mark: wrote", config.TildePath(path))
	} else {
		fmt.Println("mark: editing", config.TildePath(path))
	}
	c, err := editorCmd(path, 0)
	if err != nil {
		fmt.Println("mark:", err, "- edit the file yourself.")
		return
	}
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		fail("mark: the editor failed: %v.", err)
	}
}

func main() {
	a, err := parseArgs(os.Args[1:])
	switch {
	case errors.Is(err, errHelp):
		fmt.Print(cliHelp())
		return
	case errors.Is(err, errVersion):
		fmt.Println("mark", version)
		return
	case err != nil:
		fail("mark: %v.", err)
	}
	cfg, warnings := config.Load(config.Files()...)
	cfg.File, cfg.HistoryFile = config.Target(), history.Path()
	opened, _ := filepath.Abs(a.path)
	var last history.Place // where the reader was when this path was last opened, if history is on
	if cfg.Remember {
		last = history.Read(cfg.HistoryFile)[opened]
	}
	if a.config {
		setUpConfig(a.global, cfg)
		return
	}
	arg := a.path
	info, err := os.Stat(arg)
	var m *model
	switch {
	case err != nil:
		fail("mark: can't open %s: no such file or directory.", arg)
	case info.IsDir():
		files := discover(arg)
		if len(files) == 0 {
			abs, _ := filepath.Abs(arg)
			fail("mark: no markdown files found in %s.\nmark opens .md and .markdown files, and shows .txt files as plain text.", abs)
		}
		// start on the first file that isn't binary; the others stay in the tree and say why when opened
		i := slices.IndexFunc(files, func(f string) bool { return doc.CheckText(filepath.Join(arg, f)) == nil })
		if i < 0 {
			fail("mark: every markdown file in %s is binary.", arg)
		}
		if rel, err := filepath.Rel(opened, last.File); err == nil && last.File != "" {
			if j := slices.Index(files, rel); j >= 0 && doc.CheckText(last.File) == nil { // the file last open here
				i = j
			}
		}
		m = newModel(arg, files, filepath.Join(arg, files[i]), cfg)
	case !doc.Supported(arg):
		fail("mark: %s is not a markdown file.\nmark opens .md and .markdown files, and shows .txt files as plain text.", arg)
	default:
		if err := doc.CheckText(arg); err != nil {
			fail("mark: can't open %v.", err)
		}
		m = newModel("", nil, arg, cfg)
	}

	if len(warnings) > 0 {
		m.msg = styles.Warning.Wrap("config: " + strings.Join(warnings, "; "))
	}
	m.opened = opened
	if abs, _ := filepath.Abs(m.pending); last.File == abs {
		m.resume = &last
	}
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseAllMotion()) // motion without a button too, for hover
	// SIGHUP (terminal closed) and SIGQUIT end the program like q, so the place is saved and the terminal
	// restored; Bubble Tea already handles SIGINT and SIGTERM. Kill is the fallback when a dead terminal
	// keeps it from shutting down.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGHUP, syscall.SIGQUIT)
	go func() { <-sig; p.Quit(); time.AfterFunc(2*time.Second, p.Kill) }()
	final, err := p.Run()
	if fm, ok := final.(*model); ok { // saved even when interrupted or killed: Run still returns the model
		if err := fm.rememberPlace(); err != nil {
			fmt.Fprintln(os.Stderr, "mark: history:", err)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
