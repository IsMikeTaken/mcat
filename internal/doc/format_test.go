package doc

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func zipped(files map[string]string) string {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, body := range files {
		f, _ := w.Create(name)
		f.Write([]byte(body))
	}
	w.Close()
	return b.String()
}

func loadString(t *testing.T, name, body string, o Opts) *Doc {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Load(context.Background(), path, o)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return d
}

// Each format: what the reader must see, and what its outline must hold.
func TestFormats(t *testing.T) {
	var pic bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	_ = png.Encode(&pic, img)
	for _, c := range []struct {
		name, body string
		text       []string
		outline    []string
	}{
		{"a.mdx", "Inline <Badge text=\"b\" /> here\n\n<Note>\n\nbody\n\n</Note>\n\n```jsx\n<Keep />\n```\n", []string{`<Badge text="b" />`, "<Note>", "<Keep />"}, nil},
		{"a.json", `{"server":{"port":80},"name":"x"}`, []string{`"port": 80`}, []string{"server", "port", "name"}},
		{"a.yaml", "server:\n  port: 80\nname: x\n", []string{"port: 80"}, []string{"server", "port", "name"}},
		{"a.toml", "title = 1\n[server]\nport = 80\n", []string{"port = 80"}, []string{"title", "server", "port"}},
		{".env", "# c\nexport TOKEN=abc\n", []string{"TOKEN=abc"}, []string{"TOKEN"}},
		{"a.csv", "name,qty\n\"tea, green\",2\n", []string{"name", "tea, green │ 2"}, nil},
		{"a.log", "2026-01-01 INFO up\n2026-01-01 ERROR disk full\n", []string{"disk full"}, []string{"2026-01-01 ERROR disk full"}},
		{"a.jsonl", `{"time":"t1","level":"error","msg":"boom","id":7}`, []string{"t1 ERROR boom id=7"}, []string{"t1 ERROR boom id=7"}},
		{"a.diff", "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -1 +1 @@\n-old\n+new\n", []string{"-old", "+new"}, []string{"x.go", "@@ -1 +1 @@"}},
		{"a.html", "<html><head><style>p{}</style></head><body><h1>Title</h1><p>Some <a href=\"b.md\">link</a></p><ul><li>one</li></ul></body></html>", []string{"Title", "Some link", "• one"}, []string{"Title"}},
		{"a.xml", "<a><b id=\"1\">t</b></a>", []string{`<b id="1">t</b>`}, []string{"a", "b 1"}},
		{"a.adoc", "= Top\n\n== Part\n\n* item\n\n----\ncode\n----\n", []string{"• item", "code"}, []string{"Top", "Part"}},
		{"a.rst", "Top\n===\n\nPart\n----\n\n.. code-block:: go\n\n   x := 1\n", []string{"x := 1"}, []string{"Top", "Part"}},
		{"a.epub", zipped(map[string]string{
			"META-INF/container.xml": `<container><rootfiles><rootfile full-path="o/c.opf"/></rootfiles></container>`,
			"o/c.opf":                `<package><manifest><item id="a" href="a.xhtml"/></manifest><spine><itemref idref="a"/></spine></package>`,
			"o/a.xhtml":              `<html><body><h1>Chapter one</h1><p>Once.</p></body></html>`,
		}), []string{"Once."}, []string{"Chapter one"}},
		{"a.docx", zipped(map[string]string{"word/document.xml": `<w:document xmlns:w="w"><w:body><w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Head</w:t></w:r></w:p><w:p><w:r><w:t>Body text</w:t></w:r></w:p><w:tbl><w:tr><w:tc><w:p><w:r><w:t>cell</w:t></w:r></w:p></w:tc></w:tr></w:tbl></w:body></w:document>`}), []string{"Body text", "cell"}, []string{"Head"}},
		{"a.odt", zipped(map[string]string{"content.xml": `<office:document-content xmlns:office="o" xmlns:text="t"><office:body><text:h text:outline-level="1">Head</text:h><text:p>Body text</text:p></office:body></office:document-content>`}), []string{"Body text"}, []string{"Head"}},
		{"a.png", pic.String(), []string{"4 × 4", "▀"}, nil},
		{"a.pdf", "%PDF-1.4\x00", []string{"a.pdf", "application/pdf"}, nil},
		{"blob", "\x00\x01\x02", []string{"blob", "3 B"}, nil},
		{"LICENSE", "Permission is hereby granted", []string{"Permission"}, nil},
	} {
		d := loadString(t, c.name, c.body, optsNow(80, false))
		all := strings.Join(d.Plain, "\n")
		for _, want := range c.text {
			if !strings.Contains(all, want) {
				t.Errorf("%s: no %q in:\n%s", c.name, want, all)
			}
		}
		var titles []string
		for _, h := range d.Headings {
			titles = append(titles, h.Title)
			if h.Line < 0 || h.Line >= len(d.Lines) {
				t.Errorf("%s: heading %q at row %d of %d", c.name, h.Title, h.Line, len(d.Lines))
			}
		}
		for _, want := range c.outline {
			if !slices.Contains(titles, want) {
				t.Errorf("%s: no heading %q in %q", c.name, want, titles)
			}
		}
	}
}

// A file must never reach the terminal as control codes, however it spells them.
func TestNoControlCodes(t *testing.T) {
	hostile := "&#27;]0;x&#7; &#x1B;[2J \x07 \u009b31m `&#27;` &#13;"
	for name, body := range map[string]string{
		"a.md": "# h &#27;\n\n" + hostile + "\n\n| t |\n|---|\n| &#27; |\n", "a.mdx": hostile, "a.txt": hostile, "a.go": hostile,
		"a.csv": "a\n" + hostile, "a.html": "<p>&#27;]0;x&#7;</p><pre>&#27;[2J</pre>", "a.log": hostile, "a.json": `{"a":"\u001b[2J"}`,
	} {
		for _, line := range loadString(t, name, body, optsNow(80, false)).Plain {
			if i := strings.IndexFunc(line, func(r rune) bool { return r < 0x20 || (r >= 0x7f && r < 0xa0) }); i >= 0 {
				t.Errorf("%s: control code in %q", name, line)
			}
		}
	}
}

// Deep nesting must not be indented into gigabytes.
func TestDeepNestingStaysSmall(t *testing.T) {
	for name, src := range map[string]string{
		"a.json": strings.Repeat("[", 9000) + strings.Repeat("]", 9000),
		"a.xml":  strings.Repeat("<a>", 9000) + strings.Repeat("</a>", 9000),
	} {
		if n := len(strings.Join(loadString(t, name, src, optsNow(80, false)).Plain, "\n")); n > 5<<20 {
			t.Errorf("%s: %d bytes on screen", name, n)
		}
	}
}
