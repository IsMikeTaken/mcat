package doc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/IsMikeTaken/mcat/internal/theme"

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
	for _, h := range d.Headings {
		titles = append(titles, h.Title)
		if !strings.Contains(norm(d.Plain[h.Line]), h.Title) {
			t.Errorf("heading %q mapped to line %q", h.Title, d.Plain[h.Line])
		}
	}
	if want := []string{"Title", "Sub x b"}; !reflect.DeepEqual(titles, want) {
		t.Errorf("headings = %v, want %v", titles, want)
	}

	var targets []string
	for _, l := range d.Links {
		targets = append(targets, l.Target)
		if got := d.LinkAt(Pos{l.Line, l.Start}); got == nil || got.Target != l.Target {
			t.Errorf("linkAt start of %q = %v", l.Target, got)
		}
	}
	if want := []string{"other.md", "#title", "https://x.com"}; !reflect.DeepEqual(targets, want) {
		t.Errorf("links = %v, want %v", targets, want)
	}

	ctx := context.Background()
	if n := d.Search(ctx, "TITLE").Count(); n != 1 {
		t.Errorf("find TITLE = %d matches, want 1", n)
	}
	hits := d.Search(ctx, "other")
	if hits.Count() != 2 { // the visible link label and its destination
		t.Fatalf("find other = %d matches, want 2", hits.Count())
	}
	hits.EachAt(hits.Line(0), func(_ int, s Span) {
		if got := d.Text(Pos{s.Line, s.End - 1}, Pos{s.Line, s.Start}); got != "other" {
			t.Errorf("text of match = %q", got)
		}
	})
}

func TestTxtIsNotParsed(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"n.txt": "# not a heading\n[not](a.md) link\x1b[31m"})
	d, err := loadAt(filepath.Join(dir, "n.txt"), 60, false)
	if err != nil {
		t.Fatal(err)
	}
	plain := strings.Join(d.Plain, "\n")
	if len(d.Headings)+len(d.Links) != 0 || !strings.Contains(plain, "# not a heading") || !strings.Contains(plain, "[not](a.md) link␛[31m") {
		t.Errorf("txt was parsed or not sanitised: %q", d.Plain)
	}
}

func TestResolveAndSlug(t *testing.T) {
	if f, a := Resolve("docs/a.md", "../b%20c.md#Top"); f != "b c.md" || a != "Top" {
		t.Errorf("resolve = %q %q", f, a)
	}
	if s := Slug("Sub `x` **b**!"); s != "sub-x-b" {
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
		if len(d.Links) != 2 || d.Links[0].Target != "#x" || d.Links[1].Target != "n.md" {
			t.Errorf("width %d: links = %+v\n%s", width, d.Links, strings.Join(d.Plain, "\n"))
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
	if err := CheckText(filepath.Join(dir, "bin.md")); !errors.Is(err, errBinary) {
		t.Errorf("checkText bin.md: %v", err)
	}
	for _, f := range []string{"ok.md", "late.md"} { // only the first sniffLen bytes are checked
		if err := CheckText(filepath.Join(dir, f)); err != nil {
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
	defer func(l int64) { RenderLimit = l }(RenderLimit)
	RenderLimit = 100
	dir := t.TempDir()
	big := "# Big\n\n" + strings.Repeat("Some *words* here. ", 10)
	write(t, dir, map[string]string{"big.md": big, "small.md": "# Small\n", "big.txt": big})
	d, err := loadAt(filepath.Join(dir, "big.md"), 60, false)
	if err != nil || !d.Limited || len(d.Headings) != 0 || d.Plain[0] != "# Big" {
		t.Errorf("over the limit should be plain text: %v %+v", err, d)
	}
	if d, _ := loadAt(filepath.Join(dir, "big.md"), 60, true); d.Limited || len(d.Headings) != 1 {
		t.Errorf("full should render: limited=%v headings=%v", d.Limited, d.Headings)
	}
	if d, _ := loadAt(filepath.Join(dir, "small.md"), 60, false); d.Limited || len(d.Headings) != 1 {
		t.Errorf("under the limit should render")
	}
	if d, _ := loadAt(filepath.Join(dir, "big.txt"), 60, false); !d.Limited {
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
	for i, p := range d.Plain {
		if strings.ContainsRune(p, ' ') || ansi.StringWidth(p) != ansi.StringWidth(ansi.Strip(d.Lines[i])) {
			t.Errorf("line %d: %q", i, p)
		}
	}
	if d.Search(context.Background(), "the flowchart").Count() == 0 && d.Search(context.Background(), "flowchart").Count() == 0 {
		t.Error("find doesn't see the code")
	}
}

func TestCodeBlocks(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/guide/*.md")
	fence := regexp.MustCompile("(?m)^[ \t>]*(```|~~~)")
	for _, f := range files {
		d, err := loadAt(f, 80, false)
		if err != nil {
			t.Fatal(err)
		}
		src, _ := os.ReadFile(f)
		if want := len(fence.FindAll(src, -1)) / 2; len(d.Blocks) != want {
			t.Errorf("%s: %d blocks, want %d", f, len(d.Blocks), want)
		}
		for _, b := range d.Blocks {
			if !strings.Contains(d.Plain[b.From], b.Lang) {
				t.Errorf("%s: row %d %q has no %s label", f, b.From, d.Plain[b.From], b.Lang)
			}
			if b.Lang != "mermaid" && b.To-b.From != strings.Count(b.Code, "\n")+1 {
				t.Errorf("%s: %s block rows [%d,%d) for %d code lines", f, b.Lang, b.From, b.To, strings.Count(b.Code, "\n"))
			}
		}
	}

	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "- item\n\n  ```go\n  func f() {\n  \treturn\n  }\n  ```\n\n```\n\tx\r\n```\n"})
	d, err := loadAt(filepath.Join(dir, "a.md"), 60, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Blocks) != 2 || d.Blocks[0].Code != "func f() {\n\treturn\n}\n" || d.Blocks[1].Code != "\tx\n" || d.Blocks[1].Lang != "code" {
		t.Fatalf("blocks should keep the source's tabs: %+v", d.Blocks)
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
	plain := strings.Join(d.Plain, "\n")
	for _, want := range []string{"# not a heading", "*not bold* _x_ <b>tag</b> `tick` \\ & &amp;", "1. not a list", "- not an item", "    indented four"} {
		if !strings.Contains(plain, want) {
			t.Errorf("%q not shown literally:\n%s", want, plain)
		}
	}
	if d.Limited || len(d.Headings)+len(d.Links) != 0 || !strings.HasPrefix(d.Plain[0], "# not a heading") {
		t.Errorf("not rendered as a document (limited %v, margin %q)", d.Limited, d.Plain[0])
	}
	words := 0
	for _, l := range d.Plain {
		if ansi.StringWidth(l) > 50 {
			t.Errorf("not wrapped to 50: %q", l)
		}
		words += strings.Count(l, "word")
	}
	if words != 30 {
		t.Errorf("%d words after wrapping, want 30", words)
	}
}

func TestCodeFile(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"main.go", true},
		{"script.py", true},
		{"Program.cs", true},
		{"ci.yml", true},
		{"Makefile", true},
		{"Dockerfile", true},
		{"api.pb.go", true},
		{"notes.txt", true},
		{"README.md", true},
		{"archive.pdf", true},
		{"image.png", true},
		{"program.exe", false},
	} {
		if got := Supported(tc.name); got != tc.want {
			t.Errorf("Supported(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
	dir := t.TempDir()
	write(t, dir, map[string]string{"main.go": "package main\n\nfunc main() {}\n", "empty.go": "   \n"})
	d, err := loadAt(filepath.Join(dir, "main.go"), 60, false)
	if err != nil {
		t.Fatal(err)
	}
	if d.Empty || len(d.Blocks) != 1 || d.Blocks[0].Lang != "go" {
		t.Fatalf("unexpected code doc: empty=%v blocks=%+v", d.Empty, d.Blocks)
	}
	if plain := strings.Join(d.Plain, "\n"); !strings.Contains(plain, "package main") {
		t.Errorf("code not rendered in plain text:\n%s", plain)
	}
	empty, err := loadAt(filepath.Join(dir, "empty.go"), 60, false)
	if err != nil || !empty.Empty || len(empty.Lines) != 0 {
		t.Fatalf("empty code file: err=%v empty=%v lines=%d", err, empty.Empty, len(empty.Lines))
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

func TestLoadDocCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if d, err := Load(ctx, stress, optsNow(80, false)); !errors.Is(err, context.Canceled) || d != nil {
		t.Errorf("cancelled render: %v %v", d, err)
	}
	if out := drawAll(ctx, []codeBlock{{lang: "go", code: "x := 1\n"}}, theme.Builtin["monochrome"].Syntax()); out[0] != (drawn{}) {
		t.Errorf("cancelled drawAll still drew: %+v", out[0])
	}
}

func TestWrappedHeadingStartsAtItsVisibleRow(t *testing.T) {
	dir := t.TempDir()
	const name = "headings.md"
	write(t, dir, map[string]string{name: "# First\n\nSome text.\n\n## This heading has enough words that it must wrap across several rows\n\nMore text.\n"})
	d, err := loadAt(filepath.Join(dir, name), 30, false)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.IndexFunc(d.Plain, func(row string) bool { return strings.Contains(row, "This heading has enough") })
	if want <= 0 || len(d.Headings) != 2 || d.Headings[1].Line != want {
		t.Fatalf("headings %v, want second heading at visible row %d", d.Headings, want)
	}
}
