package main

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"mark/internal/config"
	"mark/internal/theme"
)

var update = flag.Bool("update", false, "rewrite the golden starter file")

func TestParseArgs(t *testing.T) {
	for _, c := range []struct {
		argv []string
		want cliArgs
		err  bool
	}{
		{nil, cliArgs{path: "."}, false},
		{[]string{"docs"}, cliArgs{path: "docs"}, false},
		{[]string{"--config"}, cliArgs{path: ".", config: true}, false},
		{[]string{"-c", "-g"}, cliArgs{path: ".", config: true, global: true}, false},
		{[]string{"docs", "--config", "--global"}, cliArgs{path: "docs", config: true, global: true}, false},
		{[]string{"--", "-odd.md"}, cliArgs{path: "-odd.md"}, false},
		{[]string{"--global"}, cliArgs{}, true},
		{[]string{"--nope"}, cliArgs{}, true},
		{[]string{"a", "b"}, cliArgs{}, true},
	} {
		got, err := parseArgs(c.argv)
		if (err != nil) != c.err || (!c.err && got != c.want) {
			t.Errorf("%v: %+v %v", c.argv, got, err)
		}
	}
	for _, v := range []string{"-v", "--version"} {
		if _, err := parseArgs([]string{v}); err != errVersion {
			t.Errorf("%s: %v", v, err)
		}
	}
	if _, err := parseArgs([]string{"--help"}); err != errHelp {
		t.Errorf("--help: %v", err)
	}
}

// The starter file loads cleanly as written, and with every key line uncommented; it never overwrites.
func TestScaffold(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".mark.yaml")
	s := config.Defaults()
	s.Theme, s.ThemeName = theme.Builtin["orchid"], "orchid"
	if created, err := scaffold(p, s); !created || err != nil {
		t.Fatalf("scaffold: %v %v", created, err)
	}
	got, w := config.Load(p)
	if len(w) != 0 || got.ThemeName != "orchid" {
		t.Errorf("starter file: %v %s", w, got.ThemeName)
	}
	b, _ := os.ReadFile(p)
	// the golden copy is what mark2's tests load too (TestMarkStarterFile), so both read the same file
	golden := "../testdata/config/mark-starter.yaml"
	if *update {
		os.MkdirAll(filepath.Dir(golden), 0o755)
		os.WriteFile(golden, b, 0o644)
	}
	if g, err := os.ReadFile(golden); err != nil || string(g) != string(b) {
		t.Errorf("%s is out of date (%v): run go test -run TestScaffold -update", golden, err)
	}
	open := regexp.MustCompile(`(?m)^  # ([a-z_]+: \[)`).ReplaceAllString(string(b), "  $1") // every key action, uncommented
	write(t, dir, map[string]string{"open.yaml": open})
	if _, w := config.Load(filepath.Join(dir, "open.yaml")); len(w) != 0 {
		t.Errorf("uncommented starter file: %v\n%s", w, open)
	}
	// the theme example, uncommented into a theme file, is a copy of the theme in use
	_, example, _ := strings.Cut(string(b), "For example:\n#\n")
	example, _, _ = strings.Cut(example, "\n\n")
	write(t, filepath.Join(dir, "themes"), map[string]string{"my-theme.yaml": regexp.MustCompile(`(?m)^# ?`).ReplaceAllString(example, "")})
	if got, w := config.Load(p); len(w) != 0 || got.Themes["my-theme"].Accent != theme.Builtin["orchid"].Accent || got.Themes["my-theme"].Code != "monokai" {
		t.Errorf("theme example: %v %+v\n%s", w, got.Themes["my-theme"], example)
	}
	if created, err := scaffold(p, config.Defaults()); created || err != nil {
		t.Errorf("an existing file was written again: %v %v", created, err)
	}
	if b2, _ := os.ReadFile(p); string(b2) != string(b) {
		t.Error("the existing file changed")
	}
}
