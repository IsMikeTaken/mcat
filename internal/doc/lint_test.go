package doc

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/IsMikeTaken/mcat/internal/theme"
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
	issues, err := Lint(t.Context(), filepath.Join(dir, "bad.md"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]int{}
	for _, is := range issues {
		got[is.Rule] = append(got[is.Rule], is.Line)
	}
	want := map[string][]int{
		"first-heading": {1}, "heading-increment": {3}, "trailing-space": {5}, "blank-lines": {9},
		"single-h1": {13}, "duplicate-heading": {17}, "fence-language": {19},
		"link": {23, 23, 24, 24, 24}, "image-alt": {26}, "unclosed-fence": {28},
	}
	if !reflect.DeepEqual(got, want) {
		for _, is := range issues {
			t.Logf("%d %s %s", is.Line, is.Rule, is.Text)
		}
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if issues, _ := Lint(t.Context(), filepath.Join(dir, "good.md")); len(issues) != 0 {
		t.Errorf("good.md: %v", issues)
	}
	if _, err := Lint(t.Context(), "../../testdata/reference/notes.txt"); err == nil {
		t.Error("txt files should not lint")
	}
}

func TestLintLimitsAnchorTargetReads(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"index.md": "# Contents\n\n[Guide](guide.md#guide)\n", "guide.md": "# Guide\n"})
	target := filepath.Join(dir, "guide.md")
	if err := os.Truncate(target, maxFile+1); err != nil {
		t.Fatal(err)
	}
	issues, err := Lint(t.Context(), filepath.Join(dir, "index.md"))
	if err != nil || len(issues) != 1 || !strings.Contains(issues[0].Text, "too large") {
		t.Fatalf("oversized target should be reported: %v %v", issues, err)
	}
}

func TestLintReadsUpdatedAnchorOnNextRun(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"index.md": "# Index\n\n[First](guide.md#guide) [Second](guide.md#guide)\n",
		"guide.md": "# Guide\n",
	})
	path := filepath.Join(dir, "index.md")
	if issues, err := Lint(t.Context(), path); err != nil || len(issues) != 0 {
		t.Fatalf("existing anchors: %v %v", issues, err)
	}
	write(t, dir, map[string]string{"guide.md": "# Renamed\n"})
	if issues, err := Lint(t.Context(), path); err != nil || len(issues) != 2 {
		t.Fatalf("both links should fail after renaming the heading: %v %v", issues, err)
	}
}

func TestLintEdges(t *testing.T) {
	for name, c := range map[string]struct {
		src  string
		want []string
	}{
		"repeated heading anchor": {"# A\n\n## Setup\n\n## Setup\n\n[2](#setup-1)\n", []string{"duplicate-heading"}},
		"CRLF trailing space":     {"# A\r\n\r\ntrailing \r\n", []string{"trailing-space"}},
		"fence with info inside":  {"# A\n\n```text\n```go\n```\n\ntrailing \n", []string{"trailing-space"}},
	} {
		dir := t.TempDir()
		write(t, dir, map[string]string{"a.md": c.src})
		issues, err := Lint(t.Context(), filepath.Join(dir, "a.md"))
		var got []string
		for _, is := range issues {
			got = append(got, is.Rule)
		}
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v %v, want %v", name, got, err, c.want)
		}
	}
}

func TestEmailAutolinkTarget(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "<a@example.com>\n"})
	d, err := Load(context.Background(), filepath.Join(dir, "a.md"), Opts{Width: 80, Limit: 1 << 20, Styles: theme.NewStyles(theme.Builtin["ember"], false, false)})
	if err != nil || len(d.Links) != 1 || d.Links[0].Target != "mailto:a@example.com" {
		t.Fatalf("links %+v %v", d, err)
	}
}

func TestAnchors(t *testing.T) {
	got := Anchors([]string{"Setup", "Setup!", "Setup 1", "Setup"})
	if want := []string{"setup", "setup-1", "setup-1-1", "setup-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
