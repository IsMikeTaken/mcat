package main

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestLint(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"other.md": "# Other\n\n## Real part\n",
		"bad.md": "## Starts low\n\n#### Jumps\n\ntrailing   \nhard  \nbreak is fine\n\n\n\n# One\n\n# Two\n\n" +
			"## Dup\n\n## Dup\n\n```\nno language\n```\n\n[gone](missing.md) [part](other.md#nope) [ok](other.md#real-part)\n" +
			"[self](#dup) [nowhere](#nowhere) [](other.md) []() <https://x.com>\n\n![](img.png)\n\n```go\nnever closed\n",
		"good.md": "# Good\n\nSee [other](other.md#real-part) and [below](#more).\n\n## More\n\n```go\nx := 1\n```\n",
	})
	issues, err := lint(filepath.Join(dir, "bad.md"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]int{}
	for _, is := range issues {
		got[is.rule] = append(got[is.rule], is.line)
	}
	want := map[string][]int{
		"first-heading": {1}, "heading-increment": {3}, "trailing-space": {5}, "blank-lines": {9},
		"single-h1": {13}, "duplicate-heading": {17}, "fence-language": {19},
		"link": {23, 23, 24, 24, 24}, "image-alt": {26}, "unclosed-fence": {28},
	}
	if !reflect.DeepEqual(got, want) {
		for _, is := range issues {
			t.Logf("%d %s %s", is.line, is.rule, is.text)
		}
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if issues, _ := lint(filepath.Join(dir, "good.md")); len(issues) != 0 {
		t.Errorf("good.md: %v", issues)
	}
	if _, err := lint("../testdata/reference/notes.txt"); err == nil {
		t.Error("txt files should not lint")
	}
}

func TestLintInUI(t *testing.T) {
	m := newModel("../testdata", discover("../testdata"), "../testdata/edge-cases/broken.md", defaultSettings())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	press(m, "L")
	if !m.linting || len(m.issues) == 0 || !strings.Contains(ansi.Strip(m.View()), "Lint ·") {
		t.Fatalf("lint overlay not shown: %v %q", m.linting, m.msg)
	}
	// pick the unclosed fence issue (last) and jump to it
	for range m.issues {
		press(m, "down")
	}
	is := m.issues[m.lintCur]
	press(m, "enter")
	if m.linting || !m.selected || !strings.Contains(m.msg, fmt.Sprintf("line %d", is.line)) {
		t.Fatalf("enter did not jump: %q", m.msg)
	}
	if !strings.Contains(m.doc.plain[m.selA.line], "╭─ python") { // the fence line renders as the box top
		t.Errorf("jumped to %q for %v", m.doc.plain[m.selA.line], is)
	}
	clean := newModel("../testdata", discover("../testdata"), "../testdata/guide/getting-started.md", defaultSettings())
	send(clean, tea.WindowSizeMsg{Width: 120, Height: 30})
	press(clean, "L")
	if clean.linting || !strings.Contains(clean.msg, "no issues") {
		t.Errorf("clean file: linting=%v msg=%q issues=%v", clean.linting, clean.msg, clean.issues)
	}
}

// The README, docs/ and the mermaid gallery are docs people read first; keep them lint-clean.
func TestDocsLintClean(t *testing.T) {
	for _, f := range slices.Concat([]string{"../README.md"}, discoverIn(t, "../docs"), discoverIn(t, "../testdata/mermaid")) {
		if issues, err := lint(f); err != nil || len(issues) != 0 {
			t.Errorf("%s: %v %v", f, err, issues)
		}
	}
}
