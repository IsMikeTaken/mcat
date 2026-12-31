package doc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// EPUB, DOCX and ODT are zip files of XML; their text is turned into markdown and drawn like any other.

// book reads a zip's members, no more than maxFile in all, so a small file can't unpack into a huge one.
type book struct {
	zip  *zip.ReadCloser
	left int64
}

func (b *book) read(name string) ([]byte, error) {
	f, err := b.zip.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, b.left+1))
	if b.left -= int64(len(data)); err == nil && b.left < 0 {
		err = errTooLarge
	}
	return data, err
}

func bookMarkdown(file, format string) (string, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return "", err
	}
	defer func() { _ = z.Close() }()
	b := &book{z, maxFile}
	switch format {
	case FormatEPUB:
		return b.epub()
	case FormatDOCX:
		return b.docx()
	}
	return b.odt()
}

// chapterLink marks a link from one chapter of a book to another until every chapter's title is known.
const chapterLink = "mcat-chapter:"

func (b *book) epub() (string, error) {
	data, err := b.read("META-INF/container.xml")
	if err != nil {
		return "", err
	}
	var container struct {
		Roots []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := xml.Unmarshal(data, &container); err != nil || len(container.Roots) == 0 {
		return "", errBinary
	}
	root := container.Roots[0].Path
	if data, err = b.read(root); err != nil {
		return "", err
	}
	var pack struct {
		Items []struct {
			ID   string `xml:"id,attr"`
			Href string `xml:"href,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			Ref string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	if err := xml.Unmarshal(data, &pack); err != nil {
		return "", err
	}
	href := map[string]string{}
	for _, item := range pack.Items {
		if u, err := url.PathUnescape(item.Href); err == nil {
			href[item.ID] = path.Join(path.Dir(root), u)
		}
	}
	var chapters []string
	anchors := map[string]string{} // chapter file to the anchor of its first heading
	for _, ref := range pack.Spine {
		name := href[ref.Ref]
		md, err := b.chapter(name)
		if err != nil {
			return "", err
		}
		if anchor := firstAnchor(md); anchor != "" {
			anchors[name] = anchor
		}
		chapters = append(chapters, md)
	}
	md := strings.Join(chapters, "\n---\n\n")
	for name, anchor := range anchors {
		md = strings.ReplaceAll(md, "("+chapterLink+escapeURL(name)+")", "("+anchor+")")
	}
	return md, nil
}

// chapter is one file of an EPUB as markdown. Its links to other chapters are marked with chapterLink.
func (b *book) chapter(name string) (string, error) {
	data, err := b.read(name)
	if err != nil {
		return "", err
	}
	return htmlMarkdown(clean(string(data)), func(target string) string {
		if IsExternal(target) {
			return target
		}
		file, _, _ := strings.Cut(target, "#")
		if file == "" {
			return ""
		}
		return chapterLink + path.Join(path.Dir(name), file)
	})
}

// firstAnchor is the link to the first heading of md, "" when it has none.
func firstAnchor(md string) string {
	for line := range strings.SplitSeq(md, "\n") {
		if title, ok := strings.CutPrefix(line, "#"); ok {
			return "#" + Slug(strings.TrimLeft(title, "# "))
		}
	}
	return ""
}

func xmlAttr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// paragraphs collects the text of a word processor's document as markdown blocks, table cells included.
type paragraphs struct {
	out    strings.Builder // the blocks that are done
	text   strings.Builder // the paragraph being read
	prefix string          // what the paragraph starts with: a heading's or list item's mark
	link   string          // the target of the open link
	from   int             // where in text the link's own text starts
	rows   [][]string
	cell   []string
	tables int // tables open: one can be inside another
}

func (p *paragraphs) closeParagraph() {
	s := strings.TrimSpace(p.text.String())
	p.text.Reset()
	switch {
	case s == "":
	case p.tables > 0:
		p.cell = append(p.cell, strings.ReplaceAll(s, "\\\n", " "))
	case strings.HasSuffix(p.prefix, "- "): // list items stay together
		p.out.WriteString(p.prefix + s + "\n")
	default:
		p.out.WriteString("\n" + p.prefix + s + "\n\n")
	}
}

func (p *paragraphs) openLink(target string) { p.link, p.from = target, p.text.Len() }

func (p *paragraphs) closeLink() {
	if s := p.text.String(); p.link != "" && len(s) > p.from {
		p.text.Reset()
		p.text.WriteString(s[:p.from] + "[" + s[p.from:] + "](" + escapeURL(p.link) + ")")
	}
}

func (p *paragraphs) openTable() { p.tables++ }
func (p *paragraphs) openRow()   { p.rows = append(p.rows, nil) }

func (p *paragraphs) closeCell() {
	if n := len(p.rows); n > 0 {
		p.rows[n-1] = append(p.rows[n-1], strings.Join(p.cell, " "))
	}
	p.cell = nil
}

func (p *paragraphs) closeTable() {
	if p.tables--; p.tables == 0 {
		p.out.WriteString(mdTable(p.rows))
		p.rows = nil
	}
}

// heading and listItem are the marks for a level. The level comes from the file, so it can be anything.
func heading(level int) string  { return strings.Repeat("#", min(max(level, 1), 6)) + " " }
func listItem(level int) string { return strings.Repeat("  ", min(max(level, 0), 8)) + "- " }

// document is what decode needs of a word processor's XML: a call per element and per piece of text.
type document interface {
	start(e xml.StartElement)
	chars(s string)
	end(name string)
}

func decode(data []byte, d document) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		t, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := t.(type) {
		case xml.StartElement:
			d.start(t)
		case xml.CharData:
			d.chars(string(t))
		case xml.EndElement:
			d.end(t.Name.Local)
		}
	}
}

func (b *book) docx() (string, error) {
	data, err := b.read("word/document.xml")
	if err != nil {
		return "", err
	}
	w := wordText{links: b.docxLinks()}
	if err := decode(data, &w); err != nil {
		return "", err
	}
	return w.out.String(), nil
}

// docxLinks is the target of each link, which the text names by an id. A book without them has none.
func (b *book) docxLinks() map[string]string {
	links := map[string]string{}
	data, err := b.read("word/_rels/document.xml.rels")
	if err != nil {
		return links
	}
	var rels struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if xml.Unmarshal(data, &rels) == nil {
		for _, rel := range rels.Rel {
			links[rel.ID] = rel.Target
		}
	}
	return links
}

// wordText reads the text of a DOCX file.
type wordText struct {
	paragraphs
	links        map[string]string
	bold, italic bool
	inText       bool
}

func (w *wordText) start(e xml.StartElement) {
	val := xmlAttr(e, "val")
	on := val != "0" && val != "false"
	switch e.Name.Local {
	case "p":
		w.prefix = ""
	case "pStyle":
		if level, ok := strings.CutPrefix(val, "Heading"); ok {
			n, _ := strconv.Atoi(level)
			w.prefix = heading(n)
		} else if val == "Title" {
			w.prefix = heading(1)
		}
	case "ilvl":
		n, _ := strconv.Atoi(val)
		w.prefix = listItem(n)
	case "r":
		w.bold, w.italic = false, false
	case "b":
		w.bold = on
	case "i":
		w.italic = on
	case "t":
		w.inText = true
	case "tab":
		w.text.WriteByte(' ')
	case "br":
		w.text.WriteString("\\\n")
	case "hyperlink":
		w.openLink(w.links[xmlAttr(e, "id")])
	case "tbl":
		w.openTable()
	case "tr":
		w.openRow()
	}
}

func (w *wordText) chars(s string) {
	if !w.inText {
		return
	}
	s = escapeMarkdown.Replace(s)
	if w.bold {
		s = around("**", s)
	}
	if w.italic {
		s = around("*", s)
	}
	w.text.WriteString(s)
}

func (w *wordText) end(name string) {
	switch name {
	case "t":
		w.inText = false
	case "p":
		w.closeParagraph()
	case "hyperlink":
		w.closeLink()
	case "tc":
		w.closeCell()
	case "tbl":
		w.closeTable()
	}
}

func (b *book) odt() (string, error) {
	data, err := b.read("content.xml")
	if err != nil {
		return "", err
	}
	var w openText
	if err := decode(data, &w); err != nil {
		return "", err
	}
	return w.out.String(), nil
}

// openText reads the text of an ODT file.
type openText struct {
	paragraphs
	inside int // paragraphs open around the text
	list   int // lists open
}

func (w *openText) start(e xml.StartElement) {
	switch e.Name.Local {
	case "h":
		w.inside++
		n, _ := strconv.Atoi(xmlAttr(e, "outline-level"))
		w.prefix = heading(n)
	case "p":
		w.inside++
		w.prefix = ""
		if w.list > 0 {
			w.prefix = listItem(w.list - 1)
		}
	case "list":
		w.list++
	case "s":
		n, _ := strconv.Atoi(xmlAttr(e, "c"))
		w.text.WriteString(strings.Repeat(" ", min(max(n, 1), 80)))
	case "tab":
		w.text.WriteByte(' ')
	case "line-break":
		w.text.WriteString("\\\n")
	case "a":
		w.openLink(xmlAttr(e, "href"))
	case "table":
		w.openTable()
	case "table-row":
		w.openRow()
	}
}

func (w *openText) chars(s string) {
	if w.inside > 0 {
		w.text.WriteString(escapeMarkdown.Replace(s))
	}
}

func (w *openText) end(name string) {
	switch name {
	case "h", "p":
		w.inside--
		w.closeParagraph()
	case "list":
		if w.list--; w.list == 0 {
			w.out.WriteString("\n")
		}
	case "a":
		w.closeLink()
	case "table-cell":
		w.closeCell()
	case "table":
		w.closeTable()
	}
}
