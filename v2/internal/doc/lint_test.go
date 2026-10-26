package doc

import (
	"path/filepath"
	"reflect"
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
	if _, err := Lint("../../../testdata/reference/notes.txt"); err == nil {
		t.Error("txt files should not lint")
	}
}
