package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestDocIndex(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": sample})
	d, err := loadAt(filepath.Join(dir, "a.md"), 60, false)
	if err != nil {
		t.Fatal(err)
	}

	var titles []string
	for _, h := range d.headings {
		titles = append(titles, h.title)
		if !strings.Contains(norm(d.plain[h.line]), h.title) {
			t.Errorf("heading %q mapped to line %q", h.title, d.plain[h.line])
		}
	}
	if want := []string{"Title", "Sub x b"}; !reflect.DeepEqual(titles, want) {
		t.Errorf("headings = %v, want %v", titles, want)
	}

	var targets []string
	for _, l := range d.links {
		targets = append(targets, l.target)
		if got := d.linkAt(pos{l.line, l.start}); got == nil || got.target != l.target {
			t.Errorf("linkAt start of %q = %v", l.target, got)
		}
	}
	if want := []string{"other.md", "#title", "https://x.com"}; !reflect.DeepEqual(targets, want) {
		t.Errorf("links = %v, want %v", targets, want)
	}

	if n := len(d.find("TITLE")); n != 1 {
		t.Errorf("find TITLE = %d matches, want 1", n)
	}
	if s := d.find("other")[0]; d.text(pos{s.line, s.end - 1}, pos{s.line, s.start}) != "other" {
		t.Errorf("text of match = %q", d.text(pos{s.line, s.start}, pos{s.line, s.end - 1}))
	}
}

func TestTxtIsNotParsed(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"n.txt": "# not a heading\n[not](a.md) link\x1b[31m"})
	d, err := loadAt(filepath.Join(dir, "n.txt"), 60, false)
	if err != nil {
		t.Fatal(err)
	}
	plain := strings.Join(d.plain, "\n")
	if len(d.headings)+len(d.links) != 0 || !strings.Contains(plain, "# not a heading") || !strings.Contains(plain, "[not](a.md) link␛[31m") {
		t.Errorf("txt was parsed or not sanitised: %q", d.plain)
	}
}

func TestResolveAndSlug(t *testing.T) {
	if f, a := resolve("docs/a.md", "../b%20c.md#Top"); f != "b c.md" || a != "Top" {
		t.Errorf("resolve = %q %q", f, a)
	}
	if s := slug("Sub `x` **b**!"); s != "sub-x-b" {
		t.Errorf("slug = %q", s)
	}
}

func TestWrappedLink(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"w.md": "one two three four five six [the flow below](#x) and [next](n.md)\n"})
	for _, width := range []int{20, 28, 32, 36, 40, 80} {
		d, err := loadAt(filepath.Join(dir, "w.md"), width, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(d.links) != 2 || d.links[0].target != "#x" || d.links[1].target != "n.md" {
			t.Errorf("width %d: links = %+v\n%s", width, d.links, strings.Join(d.plain, "\n"))
		}
	}
}

func TestStressAnchors(t *testing.T) {
	d, err := loadAt("../testdata/edge-cases/stress-long.md", 100, false)
	if err != nil {
		t.Fatal(err)
	}
	m := &model{doc: d, w: 140, h: 40}
	for _, l := range d.links {
		if strings.HasPrefix(l.target, "#") {
			m.msg = ""
			m.follow(l.target)
			if m.msg != "" {
				t.Errorf("%s: %s", l.target, m.msg)
			}
		}
	}
}

func TestBinaryFiles(t *testing.T) {
	dir := t.TempDir()
	late := strings.Repeat("a", sniffLen) + "\x00 past the sniffed part"
	write(t, dir, map[string]string{"bin.md": "# x\x00y", "late.md": late, "ok.md": "# ok"})
	if _, err := loadAt(filepath.Join(dir, "bin.md"), 60, false); !errors.Is(err, errBinary) || !strings.Contains(err.Error(), "bin.md") {
		t.Errorf("bin.md should be refused, naming the file: %v", err)
	}
	if err := checkText(filepath.Join(dir, "bin.md")); !errors.Is(err, errBinary) {
		t.Errorf("checkText bin.md: %v", err)
	}
	for _, f := range []string{"ok.md", "late.md"} { // only the first sniffLen bytes are checked
		if err := checkText(filepath.Join(dir, f)); err != nil {
			t.Errorf("checkText %s: %v", f, err)
		}
	}
	if b, err := readText(filepath.Join(dir, "late.md")); err != nil || string(b) != late {
		t.Errorf("readText lost the part after the sniffed head: %d bytes, %v", len(b), err)
	}
	// a binary file is refused after reading only its head
	r := strings.NewReader("\x00" + strings.Repeat("z", 10*sniffLen))
	if _, err := readHead(r); !errors.Is(err, errBinary) || r.Len() != 10*sniffLen+1-sniffLen {
		t.Errorf("readHead: %v, %d bytes left unread", err, r.Len())
	}
}

func TestRenderLimit(t *testing.T) {
	defer func(l int64) { renderLimit = l }(renderLimit)
	renderLimit = 100
	dir := t.TempDir()
	big := "# Big\n\n" + strings.Repeat("Some *words* here. ", 10)
	write(t, dir, map[string]string{"big.md": big, "small.md": "# Small\n", "big.txt": big})
	d, err := loadAt(filepath.Join(dir, "big.md"), 60, false)
	if err != nil || !d.limited || len(d.headings) != 0 || d.plain[0] != "# Big" {
		t.Errorf("over the limit should be plain text: %v %+v", err, d)
	}
	if d, _ := loadAt(filepath.Join(dir, "big.md"), 60, true); d.limited || len(d.headings) != 1 {
		t.Errorf("full should render: limited=%v headings=%v", d.limited, d.headings)
	}
	if d, _ := loadAt(filepath.Join(dir, "small.md"), 60, false); d.limited || len(d.headings) != 1 {
		t.Errorf("under the limit should render")
	}
	if d, _ := loadAt(filepath.Join(dir, "big.txt"), 60, false); !d.limited {
		t.Errorf(".txt over the limit should stay raw, like markdown")
	}
}

// Glamour v2 pads inline code with no-break spaces; the plain text has plain spaces, in the same cells.
func TestInlineCodeSpaces(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"c.md": "Run the `flowchart` example to see it.\n"})
	d, err := loadAt(filepath.Join(dir, "c.md"), 60, false)
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range d.plain {
		if strings.ContainsRune(p, ' ') || ansi.StringWidth(p) != ansi.StringWidth(ansi.Strip(d.lines[i])) {
			t.Errorf("line %d: %q", i, p)
		}
	}
	if len(d.find("the flowchart")) == 0 && len(d.find("flowchart")) == 0 {
		t.Error("find doesn't see the code")
	}
}

func TestCodeBlocks(t *testing.T) {
	files, _ := filepath.Glob("../testdata/guide/*.md")
	fence := regexp.MustCompile("(?m)^[ \t>]*(```|~~~)")
	for _, f := range files {
		d, err := loadAt(f, 80, false)
		if err != nil {
			t.Fatal(err)
		}
		src, _ := os.ReadFile(f)
		if want := len(fence.FindAll(src, -1)) / 2; len(d.blocks) != want {
			t.Errorf("%s: %d blocks, want %d", f, len(d.blocks), want)
		}
		for _, b := range d.blocks {
			if !strings.Contains(d.plain[b.from], b.lang) {
				t.Errorf("%s: row %d %q has no %s label", f, b.from, d.plain[b.from], b.lang)
			}
			if b.lang != "mermaid" && b.to-b.from != strings.Count(b.code, "\n")+1 {
				t.Errorf("%s: %s block rows [%d,%d) for %d code lines", f, b.lang, b.from, b.to, strings.Count(b.code, "\n"))
			}
		}
	}

	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "- item\n\n  ```go\n  func f() {\n  \treturn\n  }\n  ```\n\n```\n\tx\r\n```\n"})
	d, err := loadAt(filepath.Join(dir, "a.md"), 60, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.blocks) != 2 || d.blocks[0].code != "func f() {\n\treturn\n}\n" || d.blocks[1].code != "\tx\n" || d.blocks[1].lang != "code" {
		t.Fatalf("blocks should keep the source's tabs: %+v", d.blocks)
	}
}

// TestPlainViaGlamour: a .txt file goes through Glamour like a document (margins, wrapping, theme), but
// nothing in it is read as markdown.
func TestPlainViaGlamour(t *testing.T) {
	dir := t.TempDir()
	src := "# not a heading\n*not bold* _x_ <b>tag</b> `tick` \\ & &amp;\n1. not a list\n- not an item\n    indented four\n\nsecond paragraph " + strings.Repeat("word ", 30) + "\n"
	write(t, dir, map[string]string{"a.txt": src})
	d, err := loadAt(filepath.Join(dir, "a.txt"), 50, false)
	if err != nil {
		t.Fatal(err)
	}
	plain := strings.Join(d.plain, "\n")
	for _, want := range []string{"# not a heading", "*not bold* _x_ <b>tag</b> `tick` \\ & &amp;", "1. not a list", "- not an item", "    indented four"} {
		if !strings.Contains(plain, want) {
			t.Errorf("%q not shown literally:\n%s", want, plain)
		}
	}
	if d.limited || len(d.headings)+len(d.links) != 0 || !strings.HasPrefix(d.plain[0], "  ") {
		t.Errorf("not rendered as a document (limited %v, margin %q)", d.limited, d.plain[0])
	}
	words := 0
	for _, l := range d.plain {
		if ansi.StringWidth(l) > 50 {
			t.Errorf("not wrapped to 50: %q", l)
		}
		words += strings.Count(l, "word")
	}
	if words != 30 {
		t.Errorf("%d words after wrapping, want 30", words)
	}
}

// A file over maxFile is refused before it is read whole.
func TestTooLarge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.md")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	// a text head longer than sniffLen, so it isn't refused as binary first
	f.WriteString(strings.Repeat("text\n", sniffLen))
	f.Truncate(maxFile + 1) // sparse, so the test writes almost nothing
	f.Close()
	if _, err := readText(path); !errors.Is(err, errTooLarge) {
		t.Errorf("got %v, want errTooLarge", err)
	}
}
