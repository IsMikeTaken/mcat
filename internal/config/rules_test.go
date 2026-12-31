package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuleMatches(t *testing.T) {
	for _, c := range []struct {
		match, file string
		want        bool
	}{
		{"*.dat", "/a/b.dat", true},
		{"*.dat", "/a/b.md", false},
		{"logs/*.txt", "/a/logs/x.txt", true},
		{"logs/*.txt", "/a/other/x.txt", false},
		{"a/logs/*.txt", "logs/x.txt", false},
	} {
		if got := (Rule{Match: c.match}).Matches(c.file); got != c.want {
			t.Errorf("%s on %s: %v", c.match, c.file, got)
		}
	}
	// a rule made for one file is for that file only, whatever is in its name
	dir := t.TempDir()
	rule := Rule{Match: MatchFile(filepath.Join(dir, "a[1].md"))}
	if !rule.Matches(filepath.Join(dir, "a[1].md")) || rule.Matches(filepath.Join(dir, "a1.md")) {
		t.Errorf("%s matches the wrong files", rule.Match)
	}
}

func TestSetRule(t *testing.T) {
	source := func(r *Rule) { r.View = "source" }
	for _, c := range []struct{ name, before, want, err string }{
		{"no file", "", "files:\n  - match: '*.x'\n    view: source\n", ""},
		{"a new entry", "# mine\ntheme:\n  name: nord\nfiles:\n  # keep\n  - match: a\n", "# mine\ntheme:\n  name: nord\nfiles:\n  # keep\n  - match: a\n  - match: '*.x'\n    view: source\n", ""},
		{"an entry that is there", "files:\n  # why\n  - match: \"*.x\"\n    as: log\n", "files:\n  # why\n  - match: '*.x'\n    as: log\n    view: source\n", ""},
		{"files without entries", "files:\n", "files:\n  - match: '*.x'\n    view: source\n", ""},
		{"files isn't a list", "files: yes\n", "", "files is not a list"},
		{"not settings", "- a\n", "", "not a set of settings"},
		{"broken", "a: [\n", "", "yaml:"},
	} {
		path := filepath.Join(t.TempDir(), "c.yaml")
		if c.before != "" {
			if err := os.WriteFile(path, []byte(c.before), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		err := SetRule(path, "*.x", source)
		after, _ := os.ReadFile(path)
		switch {
		case c.err != "":
			if err == nil || !strings.Contains(err.Error(), c.err) || string(after) != c.before {
				t.Errorf("%s: error %v, file now %q", c.name, err, after)
			}
		case err != nil || string(after) != c.want:
			t.Errorf("%s: %v\n got %q\nwant %q", c.name, err, after, c.want)
		}
	}
}

// Every setting that isn't valid is left out and named in a warning; the rest of the file still counts.
func TestInvalidSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.yaml")
	body := `
layout: {max_width: 10, sidebar: up, focus: nowhere, sidebar_width: 500}
files:
  - as: json
  - {match: a, as: nope}
  - {match: b, view: nope}
  - {match: c, as: json, view: source}
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s, warnings := Load(path)
	all := strings.Join(warnings, "\n")
	for _, want := range []string{"max_width 10", `sidebar "up"`, `focus "nowhere"`, "entry without match", `files a: unknown format "nope"`, `files b: view "nope"`} {
		if !strings.Contains(all, want) {
			t.Errorf("no warning about %s in:\n%s", want, all)
		}
	}
	d := Defaults()
	if len(warnings) != 6 || s.MaxWidth != d.MaxWidth || s.Sidebar != d.Sidebar || s.Focus != d.Focus || s.SidebarWidth != 80 {
		t.Errorf("%d warnings, settings %+v", len(warnings), s)
	}
	if len(s.Rules) != 1 || s.Rules[0].Match != "c" {
		t.Errorf("rules: %+v", s.Rules)
	}
}
