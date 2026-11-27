package doc

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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
	issues, err := Lint(filepath.Join(dir, "bad.md"))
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
	if issues, _ := Lint(filepath.Join(dir, "good.md")); len(issues) != 0 {
		t.Errorf("good.md: %v", issues)
	}
	if _, err := Lint("../../testdata/reference/notes.txt"); err == nil {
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
	issues, err := Lint(filepath.Join(dir, "index.md"))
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
	if issues, err := Lint(path); err != nil || len(issues) != 0 {
		t.Fatalf("existing anchors: %v %v", issues, err)
	}
	write(t, dir, map[string]string{"guide.md": "# Renamed\n"})
	if issues, err := Lint(path); err != nil || len(issues) != 2 {
		t.Fatalf("both links should fail after renaming the heading: %v %v", issues, err)
	}
}
