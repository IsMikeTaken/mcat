package doc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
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
		data, err := b.read(name)
		if err != nil {
			return "", err
		}
		md, err := htmlMarkdown(clean(string(data)), func(target string) string {
			if IsExternal(target) {
				return target
			}
			file, _, _ := strings.Cut(target, "#")
			if file == "" {
				return ""
			}
			return chapterLink + path.Join(path.Dir(name), file)
		})
		if err != nil {
			return "", err
		}
		for _, line := range strings.Split(md, "\n") {
			if title, ok := strings.CutPrefix(line, "#"); ok {
				anchors[name] = "#" + Slug(strings.TrimLeft(title, "# "))
				break
			}
		}
		chapters = append(chapters, md)
	}
	md := strings.Join(chapters, "\n---\n\n")
	for name, anchor := range anchors {
		md = strings.ReplaceAll(md, "("+chapterLink+escapeURL(name)+")", "("+anchor+")")
	}
	return md, nil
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
	out, text strings.Builder
	rows      [][]string
	cell      []string
	tables    int
}

func (p *paragraphs) end(prefix string) {
	s := strings.TrimSpace(p.text.String())
	p.text.Reset()
	switch {
	case s == "":
	case p.tables > 0:
		p.cell = append(p.cell, strings.ReplaceAll(s, "\\\n", " "))
	case strings.HasSuffix(prefix, "- "): // list items stay together
		p.out.WriteString(prefix + s + "\n")
	default:
		p.out.WriteString("\n" + prefix + s + "\n\n")
	}
}

func (p *paragraphs) table(name string) {
	switch name {
	case "start":
		p.tables++
	case "row":
		p.rows = append(p.rows, nil)
	case "cell":
		if n := len(p.rows); n > 0 {
			p.rows[n-1] = append(p.rows[n-1], strings.Join(p.cell, " "))
		}
		p.cell = nil
	case "end":
		if p.tables--; p.tables == 0 {
			p.out.WriteString(mdTable(p.rows))
			p.rows = nil
		}
	}
}

func heading(level int) string { return strings.Repeat("#", min(max(level, 1), 6)) + " " }

func (b *book) docx() (string, error) {
	data, err := b.read("word/document.xml")
	if err != nil {
		return "", err
	}
	links := map[string]string{}
	if rels, err := b.read("word/_rels/document.xml.rels"); err == nil {
		var r struct {
			Rel []struct {
				ID     string `xml:"Id,attr"`
				Target string `xml:"Target,attr"`
			} `xml:"Relationship"`
		}
		if xml.Unmarshal(rels, &r) == nil {
			for _, rel := range r.Rel {
				links[rel.ID] = rel.Target
			}
		}
	}
	var p paragraphs
	prefix, bold, italic, inText, link, from := "", false, false, false, "", 0
	on := func(e xml.StartElement) bool { v := xmlAttr(e, "val"); return v != "0" && v != "false" }
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		t, err := dec.Token()
		if err == io.EOF {
			return p.out.String(), nil
		}
		if err != nil {
			return "", err
		}
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				prefix = ""
			case "pStyle":
				style := xmlAttr(t, "val")
				if level, ok := strings.CutPrefix(style, "Heading"); ok {
					n, _ := strconv.Atoi(level)
					prefix = heading(n)
				} else if style == "Title" {
					prefix = heading(1)
				}
			case "ilvl":
				n, _ := strconv.Atoi(xmlAttr(t, "val"))
				prefix = strings.Repeat("  ", n) + "- "
			case "r":
				bold, italic = false, false
			case "b":
				bold = on(t)
			case "i":
				italic = on(t)
			case "t":
				inText = true
			case "tab":
				p.text.WriteByte(' ')
			case "br":
				p.text.WriteString("\\\n")
			case "hyperlink":
				link, from = links[xmlAttr(t, "id")], p.text.Len()
			case "tbl":
				p.table("start")
			case "tr":
				p.table("row")
			}
		case xml.CharData:
			if inText {
				s := escapeMarkdown.Replace(string(t))
				if bold {
					s = around("**", s)
				}
				if italic {
					s = around("*", s)
				}
				p.text.WriteString(s)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				p.end(prefix)
			case "hyperlink":
				if s := p.text.String(); link != "" && len(s) > from {
					p.text.Reset()
					p.text.WriteString(s[:from] + "[" + s[from:] + "](" + escapeURL(link) + ")")
				}
			case "tc":
				p.table("cell")
			case "tbl":
				p.table("end")
			}
		}
	}
}

func (b *book) odt() (string, error) {
	data, err := b.read("content.xml")
	if err != nil {
		return "", err
	}
	var p paragraphs
	prefix, inside, list, link, from := "", 0, 0, "", 0
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		t, err := dec.Token()
		if err == io.EOF {
			return p.out.String(), nil
		}
		if err != nil {
			return "", err
		}
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "h", "p":
				inside++
				prefix = ""
				if t.Name.Local == "h" {
					n, _ := strconv.Atoi(xmlAttr(t, "outline-level"))
					prefix = heading(n)
				} else if list > 0 {
					prefix = strings.Repeat("  ", list-1) + "- "
				}
			case "list":
				list++
			case "s":
				n, _ := strconv.Atoi(xmlAttr(t, "c"))
				p.text.WriteString(strings.Repeat(" ", min(max(n, 1), 80)))
			case "tab":
				p.text.WriteByte(' ')
			case "line-break":
				p.text.WriteString("\\\n")
			case "a":
				link, from = xmlAttr(t, "href"), p.text.Len()
			case "table":
				p.table("start")
			case "table-row":
				p.table("row")
			}
		case xml.CharData:
			if inside > 0 {
				p.text.WriteString(escapeMarkdown.Replace(string(t)))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "h", "p":
				inside--
				p.end(prefix)
			case "list":
				if list--; list == 0 {
					p.out.WriteString("\n")
				}
			case "a":
				if s := p.text.String(); link != "" && len(s) > from {
					p.text.Reset()
					p.text.WriteString(s[:from] + "[" + s[from:] + "](" + escapeURL(link) + ")")
				}
			case "table-cell":
				p.table("cell")
			case "table":
				p.table("end")
			}
		}
	}
}
