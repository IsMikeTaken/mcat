package ui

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

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"mcat/internal/config"
	"mcat/internal/doc"
	"mcat/internal/history"
)

// version is what --version and --help print. Run sets it from package main, where builds inject it.
var version = "dev"

const usage = `usage: mcat [file.md | directory]
       mcat -c, --config [-g, --global]   edit settings and make a theme, with a live preview
                                           (./.mcat.yaml, or the global config with -g)
       mcat -v, --version                 print the version`

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format+"\n\n"+usage+"\n\nmcat --help explains more.\n", a...)
	os.Exit(1)
}

// skipDirs are dependency and build output directories omitted from file discovery.
var skipDirs = map[string]bool{
	"node_modules": true,
	"vendor":       true,
	"bin":          true,
	"obj":          true,
	"target":       true,
	"dist":         true,
	"build":        true,
	"__pycache__":  true,
	"TestResults":  true,
}

// discover lists supported files under root (relative paths), skipping hidden, dependency, and build folders.
func discover(root string) []string {
	var files []string
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries are skipped, not fatal
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (strings.HasPrefix(name, ".") || skipDirs[name]) {
				return filepath.SkipDir
			}
			return nil
		}
		if doc.Supported(path) {
			relPath, _ := filepath.Rel(root, path)
			files = append(files, relPath)
		}
		return nil
	})
	// top-level files first, so `mcat docs` opens docs/index.md rather than something nested
	slices.SortStableFunc(files, func(a, b string) int {
		return cmp.Compare(strings.Count(a, string(filepath.Separator)), strings.Count(b, string(filepath.Separator)))
	})
	return files
}

// Run is the whole program: it reads the command line, then shows the viewer or the settings editor.
// The arguments are the release values from package main. It exits the process on a usage or start error.
func Run(buildVersion, commit, date string) {
	version = buildVersion
	a, err := parseArgs(os.Args[1:])
	switch {
	case errors.Is(err, errHelp):
		_, _ = lipgloss.Println(cliHelp())
		return
	case errors.Is(err, errVersion):
		if commit != "none" {
			fmt.Printf("mcat %s (%s %s)\n", version, commit, date)
		} else {
			fmt.Println("mcat", version)
		}
		return
	case err != nil:
		fail("mcat: %v.", err)
	}
	cfg, warnings := config.Load(config.Files()...)
	cfg.File, cfg.HistoryFile = config.Target(), history.Path()
	opened, _ := filepath.Abs(a.path)
	var last history.Place // where the reader was when this path was last opened, if history is on
	if cfg.Remember {
		last = history.Read(cfg.HistoryFile)[opened]
	}
	if a.config { // the config editor; it reads the global file, then the local one, like the viewer
		path := config.Local
		if a.global {
			path = config.Path()
		}
		if err := runEditor(path, []string{config.Path(), config.Local}, cfg, warnings); err != nil {
			fmt.Fprintln(os.Stderr, "mcat:", err)
			os.Exit(1)
		}
		return
	}
	arg := a.path
	info, err := os.Stat(arg)
	var m *model
	switch {
	case err != nil:
		fail("mcat: can't open %s: no such file or directory.", arg)
	case info.IsDir():
		files := discover(arg)
		if len(files) == 0 {
			abs, _ := filepath.Abs(arg)
			fail("mcat: no supported files found in %s.\nmcat opens .md, .mdx, .markdown, .txt, and code files.", abs)
		}
		// start on the first file that isn't binary; the others stay in the tree and say why when opened
		i := slices.IndexFunc(files, func(f string) bool { return doc.CheckText(filepath.Join(arg, f)) == nil })
		if i < 0 {
			fail("mcat: every supported file in %s is binary.", arg)
		}
		if rel, err := filepath.Rel(opened, last.File); err == nil && last.File != "" {
			if j := slices.Index(files, rel); j >= 0 && doc.CheckText(last.File) == nil { // the file last open here
				i = j
			}
		}
		m = newModel(arg, files, filepath.Join(arg, files[i]), cfg)
	case !doc.Supported(arg):
		fail("mcat: %s is not a supported file.\nmcat opens .md, .mdx, .markdown, .txt, and code files.", arg)
	default:
		if err := doc.CheckText(arg); err != nil {
			fail("mcat: can't open %v.", err)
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
	p := tea.NewProgram(m)
	// SIGHUP (terminal closed) and SIGQUIT end the program like q, so the place is saved and the terminal
	// restored; Bubble Tea already handles SIGINT and SIGTERM. Kill is the fallback when a dead terminal
	// keeps it from shutting down.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGHUP, syscall.SIGQUIT)
	go func() { <-sig; p.Quit(); time.AfterFunc(2*time.Second, p.Kill) }()
	final, err := p.Run()
	if fm, ok := final.(*model); ok { // saved even when interrupted or killed: Run still returns the model
		if err := fm.rememberPlace(); err != nil {
			fmt.Fprintln(os.Stderr, "mcat: history:", err)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
