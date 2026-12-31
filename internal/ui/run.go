package ui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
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
	"github.com/charmbracelet/x/term"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/doc"
	"github.com/IsMikeTaken/mcat/internal/history"
	"github.com/IsMikeTaken/mcat/internal/theme"
)

// version is what --version and --help print. Run sets it from package main, where builds inject it.
var version = "dev"

const usage = `usage: mcat [file | directory]
       mcat render [options] file | -     print a file as mcat draws it
       mcat -c, --config [-g, --global]   edit settings and make a theme, with a live preview
                                           (./.mcat.yaml, or the global config with -g)
       mcat -v, --version                 print the version`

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

// browse is what a folder listing shows and leaves out.
type browse struct {
	hidden bool     // hidden files and folders too
	ignore []string // globs of names or paths
}

func (b browse) skips(path string) bool {
	return slices.ContainsFunc(b.ignore, func(pattern string) bool { return config.Rule{Match: pattern}.Matches(path) })
}

// discover lists supported files under root (relative paths), skipping hidden, dependency, and build folders.
func discover(root string, options ...browse) []string {
	var opts browse
	if len(options) > 0 {
		opts = options[0]
	}
	var files []string
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries are skipped, not fatal
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (!opts.hidden && strings.HasPrefix(name, ".") || name == ".git" || skipDirs[name] || opts.skips(path)) {
				return filepath.SkipDir
			}
			return nil
		}
		if doc.Supported(path) && !opts.skips(path) && (opts.hidden || !strings.HasPrefix(entry.Name(), ".") || doc.FormatOf(path) == doc.FormatEnv) {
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

// Run is the whole program: it reads the command line, then prints a file, or shows the viewer or the
// settings editor. The arguments are the release values from package main. It exits the process on an error.
func Run(buildVersion, commit, date string) {
	version = buildVersion
	args, err := parseArgs(os.Args[1:])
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
		err = usageError{err}
	default:
		err = start(args)
	}
	if err == nil {
		return
	}
	if _, ok := errors.AsType[usageError](err); ok {
		fmt.Fprintf(os.Stderr, "mcat: %v.\n\n%s\n\nmcat --help explains more.\n", err, usage)
	} else {
		fmt.Fprintln(os.Stderr, "mcat:", err)
	}
	os.Exit(1)
}

// usageError is a problem with what was asked for on the command line. Its message comes with the usage.
type usageError struct{ error }

func (e usageError) Unwrap() error { return e.error }

// start does what the command line asks for.
func start(a cliArgs) error {
	cfg, warnings := config.Load(config.Files()...)
	cfg.File, cfg.HistoryFile, cfg.BookmarksFile = config.Target(), history.Path(), history.BookmarksPath()
	if a.render {
		return renderTo(os.Stdout, a, cfg)
	}
	if a.config { // it reads the global file, then the local one, like the viewer
		path := config.Local
		if a.global {
			path = config.Path()
		}
		return runEditor(path, []string{config.Path(), config.Local}, cfg, warnings)
	}
	if a.path == "-" || len(os.Args) == 1 && stdinHasInput() {
		path, remove, err := spool(os.Stdin, a.as)
		if err != nil {
			return usageError{err}
		}
		defer remove()
		a.path, cfg.Remember, cfg.ForgetHistory = path, false, false
	}
	return runViewer(a, cfg, warnings)
}

// runViewer shows a file or a folder until the reader quits, and saves the place they were.
func runViewer(a cliArgs, cfg config.Settings, warnings []string) error {
	opened, _ := filepath.Abs(a.path)
	var last history.Place // where the reader was when this path was last opened, if history is on
	if cfg.Remember {
		last = history.Read(cfg.HistoryFile)[opened]
	}
	m, err := modelFor(a, cfg, last)
	if err != nil {
		return usageError{err}
	}
	if len(warnings) > 0 {
		m.msg = styles.Warning.Wrap("config: " + strings.Join(warnings, "; "))
	}
	m.opened = opened
	if abs, _ := filepath.Abs(m.pending); last.File == abs {
		m.resume = &last
	}
	p := tea.NewProgram(m)
	quitOnHangup(p)
	final, err := p.Run()
	if fm, ok := final.(*model); ok { // saved even when interrupted or killed: Run still returns the model
		if err := fm.rememberPlace(); err != nil {
			fmt.Fprintln(os.Stderr, "mcat: history:", err)
		}
	}
	return err
}

// quitOnHangup ends the program like q when the terminal is closed (SIGHUP) or on SIGQUIT, so the place is
// saved and the terminal restored. Bubble Tea already handles SIGINT and SIGTERM. Kill is the fallback
// when a dead terminal keeps it from shutting down.
func quitOnHangup(p *tea.Program) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGHUP, syscall.SIGQUIT)
	go func() {
		<-sig
		p.Quit()
		time.AfterFunc(2*time.Second, p.Kill)
	}()
}

// modelFor builds the viewer for the path on the command line.
func modelFor(a cliArgs, cfg config.Settings, last history.Place) (*model, error) {
	info, err := os.Stat(a.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("can't open %s: no such file or directory", a.path)
	case err != nil:
		return nil, fmt.Errorf("can't open %w", err)
	case info.IsDir():
		files := discover(a.path, browse{cfg.Hidden, cfg.Ignore})
		first, err := firstFile(a.path, files, last)
		if err != nil {
			return nil, err
		}
		return newModel(a.path, files, filepath.Join(a.path, first), cfg), nil
	}
	if a.as == "" {
		if err := doc.Readable(a.path); err != nil {
			return nil, fmt.Errorf("can't open %w", err)
		}
	}
	m := newModel("", nil, a.path, cfg)
	if a.as != "" {
		v := m.viewOf(a.path)
		v.As = a.as
		m.views[a.path] = v
	}
	return m, nil
}

// firstFile is the file of root to start on: the one last open here, or else the first that isn't binary.
// The binary ones stay in the tree and say what they are when opened.
func firstFile(root string, files []string, last history.Place) (string, error) {
	abs, _ := filepath.Abs(root)
	if len(files) == 0 {
		return "", fmt.Errorf("no supported files found in %s", abs)
	}
	if rel, err := filepath.Rel(abs, last.File); err == nil && last.File != "" {
		if slices.Contains(files, rel) && doc.Readable(last.File) == nil {
			return rel, nil
		}
	}
	readable := func(f string) bool { return doc.Readable(filepath.Join(root, f)) == nil }
	i := slices.IndexFunc(files, func(f string) bool { return !doc.Secondary(f) && readable(f) })
	if i < 0 {
		i = slices.IndexFunc(files, readable)
	}
	if i < 0 {
		return "", fmt.Errorf("no file in %s can be read", root)
	}
	return files[i], nil
}

// stdinHasInput reports a pipe or a redirected file. A closed or absent input, such as /dev/null, is neither.
func stdinHasInput() bool {
	info, err := os.Stdin.Stat()
	return err == nil && (info.Mode()&os.ModeNamedPipe != 0 || info.Mode().IsRegular())
}

// maxInput is how much piped input is read.
const maxInput = 16 << 20

// spool saves piped input to a file of its own, named for what it looks like, so it is read like any other.
// The caller removes the file with remove.
func spool(in io.Reader, as string) (path string, remove func(), err error) {
	b, err := io.ReadAll(io.LimitReader(in, maxInput+1))
	if err != nil {
		return "", nil, err
	}
	if len(b) > maxInput {
		return "", nil, errors.New("input too large to show (over 16 MiB)")
	}
	dir, err := os.MkdirTemp("", "mcat-")
	if err != nil {
		return "", nil, err
	}
	remove = func() { _ = os.RemoveAll(dir) }
	ext := doc.Sniff(b)
	if as == doc.FormatMarkdown {
		ext = ".md"
	}
	path = filepath.Join(dir, "stdin"+ext)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		remove()
		return "", nil, err
	}
	return path, remove, nil
}

// renderTo prints a file as the viewer would draw it, without colours into a pipe.
func renderTo(out io.Writer, a cliArgs, cfg config.Settings) error {
	path := a.path
	if path == "-" {
		spooled, remove, err := spool(os.Stdin, a.as)
		if err != nil {
			return err
		}
		defer remove()
		path = spooled
	}
	v := doc.View{Numbers: cfg.LineNumbers}
	for _, r := range cfg.Rules {
		if r.Matches(path) {
			applyRule(r, &v)
		}
	}
	v.Source = v.Source || a.source
	v.As = cmp.Or(a.as, v.As)
	width := a.width
	if width == 0 {
		width = 80
		if w, _, err := term.GetSize(os.Stdout.Fd()); err == nil && w >= 20 {
			width = w
		}
		if cfg.MaxWidth > 0 {
			width = min(width, cfg.MaxWidth)
		}
	}
	d, err := doc.Load(context.Background(), path, doc.Opts{Width: width, Full: true, Limit: doc.RenderLimit, View: v, Styles: theme.NewStyles(cfg.Theme, false, false)})
	if err != nil {
		return err
	}
	lines := d.Lines
	if a.plain {
		lines = d.Plain
	}
	text := strings.Join(lines, "\n") + "\n"
	if a.colour {
		_, err = io.WriteString(out, text)
		return err
	}
	_, err = lipgloss.Fprint(out, text)
	return err
}
