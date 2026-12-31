package ui

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/doc"
	"github.com/IsMikeTaken/mcat/internal/history"
)

func TestFirstFile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"LICENSE": "x", "a.md": "\x00", "b.md": "# B", "c.md": "# C"})
	files := []string{"LICENSE", "a.md", "b.md", "c.md"}
	at := func(name string) history.Place { return history.Place{File: filepath.Join(dir, name)} }
	for _, c := range []struct {
		name  string
		files []string
		last  history.Place
		want  string // "" for an error
	}{
		{"neither the licence nor a binary file", files, history.Place{}, "b.md"},
		{"the file open last time", files, at("c.md"), "c.md"},
		{"unless it is gone", files, at("gone.md"), "b.md"},
		{"or can't be read", files, at("a.md"), "b.md"},
		{"a licence when there is nothing else", files[:2], history.Place{}, "LICENSE"},
		{"nothing to read", files[1:2], history.Place{}, ""},
		{"no files", nil, history.Place{}, ""},
	} {
		got, err := firstFile(dir, c.files, c.last)
		if got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
}

func TestModelForPath(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# A", "sub/b.md": "# B", "x.dat": "a;b", "bad.md": "\x00", "empty/x.unknown": ""})
	open := func(a cliArgs) (*model, error) {
		a.path = filepath.Join(dir, a.path)
		return modelFor(a, config.Defaults(), history.Place{})
	}
	m, err := open(cliArgs{})
	if err != nil || filepath.Base(m.pending) != "a.md" || len(m.paths) != 3 {
		t.Fatalf("a folder: %v", err)
	}
	m, err = open(cliArgs{path: "x.dat", as: doc.FormatCSV})
	if err != nil || m.viewOf(m.pending).As != doc.FormatCSV {
		t.Errorf("--as: %v", err)
	}
	for path, want := range map[string]string{"none.md": "no such file", "bad.md": "can't open", "empty": "no supported files"} {
		if _, err := open(cliArgs{path: path}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", path, err, want)
		}
	}
}

func TestBrowseOptions(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "", ".env": "", ".hidden.md": "", ".h/b.md": "", "gen/c.md": "", ".git/d.md": ""})
	list := func(b browse) []string {
		files := discover(dir, b)
		for i, f := range files {
			files[i] = filepath.ToSlash(f)
		}
		slices.Sort(files)
		return files
	}
	if got, want := list(browse{ignore: []string{"gen"}}), []string{".env", "a.md"}; !slices.Equal(got, want) {
		t.Errorf("ignoring gen: got %q, want %q", got, want)
	}
	if got, want := list(browse{hidden: true}), []string{".env", ".h/b.md", ".hidden.md", "a.md", "gen/c.md"}; !slices.Equal(got, want) {
		t.Errorf("hidden files too: got %q, want %q", got, want)
	}
}

func TestRenderOptions(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# Title\n\n**bold**\n", "a.dat": "x;y\n1;2\n"})
	printed := func(name string, a cliArgs, cfg config.Settings) string {
		t.Helper()
		var out strings.Builder
		a.path = filepath.Join(dir, name)
		if err := renderTo(&out, a, cfg); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	cfg := config.Defaults()
	if got := printed("a.md", cliArgs{source: true, plain: true}, cfg); !strings.Contains(got, "**bold**") {
		t.Errorf("--source printed:\n%s", got)
	}
	if got := printed("a.md", cliArgs{colour: true}, cfg); !strings.Contains(got, "\x1b[") {
		t.Error("--color printed no colours")
	}
	if got := printed("a.md", cliArgs{}, cfg); strings.Contains(got, "\x1b[") {
		t.Error("colours in a pipe")
	}
	cfg.Rules = []config.Rule{{Match: "*.dat", As: doc.FormatCSV}}
	if got := printed("a.dat", cliArgs{}, cfg); !strings.Contains(got, "x │ y") {
		t.Errorf("a files: rule isn't used:\n%s", got)
	}
	if got := printed("a.dat", cliArgs{as: doc.FormatText}, cfg); !strings.Contains(got, "x;y") {
		t.Errorf("--as doesn't win from a rule:\n%s", got)
	}
	if err := renderTo(io.Discard, cliArgs{path: filepath.Join(dir, "none.md")}, cfg); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a missing file: %v", err)
	}
}

func TestSpool(t *testing.T) {
	path, remove, err := spool(strings.NewReader("a"), doc.FormatMarkdown)
	if err != nil || filepath.Ext(path) != ".md" {
		t.Fatalf("%s %v", path, err)
	}
	remove()
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the folder is still there: %v", err)
	}
	if _, _, err := spool(strings.NewReader(strings.Repeat("x", maxInput+1)), ""); err == nil {
		t.Error("too much input is taken")
	}
}

// start reports what is wrong with the command line, with the usage, before it takes over the terminal.
func TestStartErrors(t *testing.T) {
	t.Setenv("MCAT_CONFIG", filepath.Join(t.TempDir(), "config.yaml"))
	missing := filepath.Join(t.TempDir(), "none.md")
	if _, ok := errors.AsType[usageError](start(cliArgs{path: missing})); !ok {
		t.Error("a missing file isn't a usage error")
	}
	if err := start(cliArgs{path: missing, render: true}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("render: %v", err)
	}
}
