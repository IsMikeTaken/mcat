package doc

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func bookOf(t *testing.T, format string, files map[string]string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, map[string]string{"book": zipped(files)})
	md, err := bookMarkdown(filepath.Join(dir, "book"), format)
	return strings.TrimSpace(md), err
}

func docx(body string) map[string]string {
	return map[string]string{
		"word/document.xml":            `<w:document xmlns:w="w" xmlns:r="r"><w:body>` + body + `</w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="r1" Target="https://x.com/a b"/></Relationships>`,
	}
}

func TestDOCX(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"title and headings", `<w:p><w:pPr><w:pStyle w:val="Title"/></w:pPr><w:r><w:t>Top</w:t></w:r></w:p><w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:t>Part</w:t></w:r></w:p>`,
			"# Top\n\n\n## Part"},
		{"marks end with their run", `<w:p><w:r><w:rPr><w:b/><w:i w:val="0"/></w:rPr><w:t>bold</w:t></w:r><w:r><w:t xml:space="preserve"> plain </w:t></w:r><w:r><w:rPr><w:i/></w:rPr><w:t>slanted</w:t></w:r></w:p>`,
			"**bold** plain *slanted*"},
		{"list", `<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/></w:numPr></w:pPr><w:r><w:t>one</w:t></w:r></w:p><w:p><w:pPr><w:numPr><w:ilvl w:val="1"/></w:numPr></w:pPr><w:r><w:t>inside</w:t></w:r></w:p>`,
			"- one\n  - inside"},
		{"list levels out of range", `<w:p><w:pPr><w:ilvl w:val="-5"/></w:pPr><w:r><w:t>low</w:t></w:r></w:p><w:p><w:pPr><w:ilvl w:val="999999999"/></w:pPr><w:r><w:t>high</w:t></w:r></w:p>`,
			"- low\n" + strings.Repeat("  ", 8) + "- high"},
		{"link", `<w:p><w:hyperlink r:id="r1"><w:r><w:t>site</w:t></w:r></w:hyperlink> <w:hyperlink r:id="none"><w:r><w:t>, text</w:t></w:r></w:hyperlink></w:p>`,
			"[site](https://x.com/a%20b), text"},
		{"tab and line break", `<w:p><w:r><w:t>a</w:t><w:tab/><w:t>b</w:t><w:br/><w:t>c</w:t></w:r></w:p>`, "a b\\\nc"},
		{"table", `<w:tbl><w:tr><w:tc><w:p><w:r><w:t>a</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>b</w:t></w:r></w:p><w:p><w:r><w:t>b2</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`,
			"| a | b b2 |\n| --- | --- |"},
		{"text that looks like markdown", `<w:p><w:r><w:t># *x*</w:t></w:r></w:p>`, `\# \*x\*`},
	} {
		if got, err := bookOf(t, FormatDOCX, docx(c.body)); err != nil || got != c.want {
			t.Errorf("%s: %v\n got %q\nwant %q", c.name, err, got, c.want)
		}
	}
}

func TestODT(t *testing.T) {
	const open, end = `<office:document-content xmlns:office="o" xmlns:text="t" xmlns:table="b" xmlns:xlink="x"><office:body>`, `</office:body></office:document-content>`
	for _, c := range []struct{ name, body, want string }{
		{"headings", `<text:h text:outline-level="2">Part</text:h><text:p>text</text:p>`, "## Part\n\n\ntext"},
		{"nested list", `<text:list><text:list-item><text:p>one</text:p><text:list><text:list-item><text:p>inside</text:p></text:list-item></text:list></text:list-item></text:list><text:p>after</text:p>`,
			"- one\n  - inside\n\n\nafter"},
		{"link and spacing", `<text:p>see<text:s text:c="2"/><text:a xlink:href="a.md">this</text:a><text:tab/>x<text:line-break/>y</text:p>`, "see  [this](a.md) x\\\ny"},
		{"table", `<table:table><table:table-row><table:table-cell><text:p>a</text:p></table:table-cell><table:table-cell><text:p>b</text:p></table:table-cell></table:table-row></table:table>`,
			"| a | b |\n| --- | --- |"},
	} {
		got, err := bookOf(t, FormatODT, map[string]string{"content.xml": open + c.body + end})
		if err != nil || got != c.want {
			t.Errorf("%s: %v\n got %q\nwant %q", c.name, err, got, c.want)
		}
	}
}

// The links between the chapters of a book lead to the headings the chapters start with.
func TestEPUBLinks(t *testing.T) {
	got, err := bookOf(t, FormatEPUB, map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="o/c.opf"/></rootfiles></container>`,
		"o/c.opf": `<package><manifest><item id="a" href="a.xhtml"/><item id="b" href="part%20two.xhtml"/></manifest>
			<spine><itemref idref="a"/><itemref idref="b"/></spine></package>`,
		"o/a.xhtml":        `<h1>One</h1><p><a href="part%20two.xhtml#x">next</a> <a href="https://x.com">site</a> <a href="#note">note</a></p>`,
		"o/part two.xhtml": `<h1>Part two</h1><p>end</p>`,
	})
	want := "# One\n\n[next](#part-two) [site](https://x.com) note\n\n---\n\n# Part two\n\nend"
	if err != nil || got != want {
		t.Errorf("%v\n got %q\nwant %q", err, got, want)
	}
}

func TestBrokenBooks(t *testing.T) {
	const container = `<container><rootfiles><rootfile full-path="c.opf"/></rootfiles></container>`
	for _, c := range []struct {
		name, format string
		files        map[string]string
	}{
		{"no document", FormatDOCX, map[string]string{"x": ""}},
		{"cut off document", FormatDOCX, map[string]string{"word/document.xml": "<w><p>"}},
		{"no content", FormatODT, map[string]string{"x": ""}},
		{"cut off content", FormatODT, map[string]string{"content.xml": "<a><b>"}},
		{"no container", FormatEPUB, map[string]string{"x": ""}},
		{"empty container", FormatEPUB, map[string]string{"META-INF/container.xml": "<container/>"}},
		{"no package", FormatEPUB, map[string]string{"META-INF/container.xml": container}},
		{"broken package", FormatEPUB, map[string]string{"META-INF/container.xml": container, "c.opf": "<package"}},
		{"no chapter", FormatEPUB, map[string]string{"META-INF/container.xml": container, "c.opf": `<package><spine><itemref idref="a"/></spine></package>`}},
	} {
		if _, err := bookOf(t, c.format, c.files); err == nil {
			t.Errorf("%s: read without an error", c.name)
		}
	}
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.docx": "not a zip"})
	if _, err := loadAt(filepath.Join(dir, "a.docx"), 80, false); err == nil || !strings.HasPrefix(err.Error(), "a.docx: ") {
		t.Errorf("a file that isn't a zip: %v", err)
	}
}

// A small file must not unpack into a huge one.
func TestBookSizeLimit(t *testing.T) {
	_, err := bookOf(t, FormatDOCX, map[string]string{"word/document.xml": strings.Repeat(" ", maxFile+1)})
	if !errors.Is(err, errTooLarge) {
		t.Errorf("got %v, want %v", err, errTooLarge)
	}
}
