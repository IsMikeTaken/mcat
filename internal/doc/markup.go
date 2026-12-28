package doc

import (
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// HTML, AsciiDoc and reStructuredText are turned into markdown and drawn by the same pipeline, so headings,
// links, code, tables, find and themes work in them without a second renderer.

func markupMarkdown(src, format string) (string, error) {
	switch format {
	case FormatASCIIDoc:
		return adocMarkdown(src), nil
	case FormatRST:
		return rstMarkdown(src), nil
	}
	return htmlMarkdown(src, nil)
}

// htmlMarkdown converts a page. link rewrites each link's target; "" drops the link and keeps its text.
func htmlMarkdown(src string, link func(string) string) (string, error) {
	root, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return "", err
	}
	if main := findElement(root, atom.Main, atom.Article); main != nil { // the article, without the page around it
		root = main
	}
	c := converter{link: link}
	return tidy(c.node(root)), nil
}

func findElement(n *html.Node, names ...atom.Atom) *html.Node {
	for _, name := range names {
		if n.Type == html.ElementNode && n.DataAtom == name {
			return n
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findElement(c, names...); found != nil {
			return found
		}
	}
	return nil
}

var blankRuns = regexp.MustCompile(`\n[ \t]*\n(?:[ \t]*\n)+`)

func tidy(md string) string { return strings.TrimSpace(blankRuns.ReplaceAllString(md, "\n\n")) + "\n" }

// escapeMarkdown keeps a page's text from being read as markdown.
var escapeMarkdown = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `\`, `\\`, "`", "\\`",
	"*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "#", `\#`, "|", `\|`)

var spaces = regexp.MustCompile(`\s+`)

type converter struct{ link func(string) string }

func (c *converter) children(n *html.Node) string {
	var b strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		s := c.node(child)
		if strings.HasSuffix(b.String(), "\n") {
			s = strings.TrimLeft(s, " ")
		}
		b.WriteString(s)
	}
	return b.String()
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func textOf(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(textOf(c))
	}
	return b.String()
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\\\n", " ")), " ")
}

func around(mark, s string) string {
	t := strings.TrimSpace(s)
	if t == "" || strings.Contains(t, "\n") {
		return s
	}
	return strings.Replace(s, t, mark+t+mark, 1)
}

func fenced(lang, code string) string {
	fence := "```"
	for strings.Contains(code, fence) {
		fence += "`"
	}
	return "\n\n" + fence + lang + "\n" + strings.Trim(code, "\n") + "\n" + fence + "\n\n"
}

func escapeURL(u string) string {
	return strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29", "<", "%3C", ">", "%3E", "\n", "").Replace(u)
}

func (c *converter) node(n *html.Node) string {
	if n.Type == html.TextNode {
		return escapeMarkdown.Replace(spaces.ReplaceAllString(n.Data, " "))
	}
	if n.Type == html.CommentNode {
		return ""
	}
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Head, atom.Noscript, atom.Template, atom.Svg:
		return ""
	case atom.Pre:
		lang := ""
		if code := findElement(n, atom.Code); code != nil {
			for _, class := range strings.Fields(attr(code, "class")) {
				if l, ok := strings.CutPrefix(class, "language-"); ok {
					lang = l
				}
			}
		}
		return fenced(lang, textOf(n))
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		code := oneLine(textOf(n))
		if code == "" {
			return ""
		}
		if strings.Contains(code, "`") {
			return "`` " + code + " ``"
		}
		return "`" + code + "`"
	case atom.Ul, atom.Ol, atom.Menu:
		var b strings.Builder
		i, _ := strconv.Atoi(attr(n, "start"))
		i = max(i, 1)
		for li := n.FirstChild; li != nil; li = li.NextSibling {
			if li.DataAtom != atom.Li {
				continue
			}
			marker := "- "
			if n.DataAtom == atom.Ol {
				marker = strconv.Itoa(i) + ". "
				i++
			}
			body := strings.TrimSpace(blankRuns.ReplaceAllString(c.children(li), "\n\n"))
			body = strings.ReplaceAll(body, "\n\n", "\n") // a tight list
			b.WriteString(marker + strings.ReplaceAll(body, "\n", "\n"+strings.Repeat(" ", len(marker))) + "\n")
		}
		return "\n\n" + b.String() + "\n"
	case atom.Table:
		return c.table(n)
	}
	inner := c.children(n)
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		return "\n\n" + strings.Repeat("#", int(n.Data[1]-'0')) + " " + oneLine(inner) + "\n\n"
	case atom.P, atom.Div, atom.Section, atom.Article, atom.Main, atom.Header, atom.Footer, atom.Nav, atom.Aside,
		atom.Figure, atom.Figcaption, atom.Details, atom.Summary, atom.Dl, atom.Dt, atom.Dd, atom.Form:
		return "\n\n" + strings.TrimSpace(inner) + "\n\n"
	case atom.Br:
		return "\\\n"
	case atom.Hr:
		return "\n\n---\n\n"
	case atom.A:
		target, label := attr(n, "href"), oneLine(inner)
		if c.link != nil && target != "" {
			target = c.link(target)
		}
		if target == "" || label == "" || strings.HasPrefix(target, "javascript:") {
			return inner
		}
		return "[" + label + "](" + escapeURL(target) + ")"
	case atom.Img:
		if alt := attr(n, "alt"); alt != "" {
			return "![" + escapeMarkdown.Replace(oneLine(alt)) + "](" + escapeURL(attr(n, "src")) + ")"
		}
		return ""
	case atom.Em, atom.I:
		return around("*", inner)
	case atom.Strong, atom.B:
		return around("**", inner)
	case atom.Del, atom.S:
		return around("~~", inner)
	case atom.Blockquote:
		return "\n\n> " + strings.ReplaceAll(strings.TrimSpace(blankRuns.ReplaceAllString(inner, "\n\n")), "\n", "\n> ") + "\n\n"
	}
	return inner
}

func (c *converter) table(n *html.Node) string {
	var rows [][]string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.DataAtom == atom.Tr {
			var row []string
			for cell := n.FirstChild; cell != nil; cell = cell.NextSibling {
				if cell.DataAtom == atom.Td || cell.DataAtom == atom.Th {
					row = append(row, oneLine(c.children(cell)))
				}
			}
			rows = append(rows, row)
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(n)
	return mdTable(rows)
}

// mdTable writes rows as a markdown table, the first as its header.
func mdTable(rows [][]string) string {
	columns := 0
	for _, r := range rows {
		columns = max(columns, len(r))
	}
	if columns == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n")
	for i, r := range rows {
		for len(r) < columns {
			r = append(r, "")
		}
		b.WriteString("| " + strings.Join(r, " | ") + " |\n")
		if i == 0 {
			b.WriteString(strings.Repeat("| --- ", columns) + "|\n")
		}
	}
	b.WriteString("\n")
	return b.String()
}

var (
	adocHead  = regexp.MustCompile(`^(={1,6})\s+(.+)$`)
	adocItem  = regexp.MustCompile(`^\s*(\*+|\.+|-)\s+(.*)$`)
	adocNote  = regexp.MustCompile(`^(NOTE|TIP|IMPORTANT|WARNING|CAUTION):\s+(.*)$`)
	adocLink  = regexp.MustCompile(`(?:link:)?((?:https?://|mailto:)[^\s\[\]]+|link:[^\s\[\]]+)\[([^\]]*)\]`)
	adocImage = regexp.MustCompile(`image::?([^\s\[\]]+)\[([^\]]*)\]`)
	adocBold  = regexp.MustCompile(`(^|[\s(])\*([^*\s](?:[^*]*[^*\s])?)\*`)
)

func adocInline(s string) string {
	s = adocImage.ReplaceAllString(s, "![$2]($1)")
	s = adocLink.ReplaceAllStringFunc(s, func(m string) string {
		p := adocLink.FindStringSubmatch(m)
		target := strings.TrimPrefix(p[1], "link:")
		if p[2] == "" {
			return target
		}
		return "[" + p[2] + "](" + target + ")"
	})
	return adocBold.ReplaceAllString(s, "$1**$2**")
}

func adocMarkdown(src string) string {
	var b strings.Builder
	lang, fence, table := "", "", false
	var rows [][]string
	for _, line := range strings.Split(src, "\n") {
		t := strings.TrimRight(line, " ")
		switch {
		case fence != "":
			if t == fence {
				fence = ""
				b.WriteString("````\n\n")
				continue
			}
			b.WriteString(line + "\n")
		case t == "|===":
			if table {
				b.WriteString(mdTable(rows))
				rows = nil
			}
			table = !table
		case table:
			if rest, ok := strings.CutPrefix(t, "|"); ok {
				var cells []string
				for _, c := range strings.Split(rest, "|") {
					cells = append(cells, adocInline(strings.TrimSpace(c)))
				}
				if len(cells) == 1 && len(rows) > 1 && len(rows[len(rows)-1]) < len(rows[0]) {
					rows[len(rows)-1] = append(rows[len(rows)-1], cells...) // one cell to a line
				} else {
					rows = append(rows, cells)
				}
			}
		case strings.HasPrefix(t, "[source"):
			_, lang, _ = strings.Cut(strings.Trim(t, "[]"), ",")
			lang, _, _ = strings.Cut(lang, ",")
		case t == "----" || t == "....":
			fence = t
			b.WriteString("\n````" + strings.TrimSpace(lang) + "\n")
			lang = ""
		case strings.HasPrefix(t, "//"), strings.HasPrefix(t, ":") && strings.Count(t, ":") >= 2, strings.HasPrefix(t, "["):
			// comments, attributes and block options
		case adocHead.MatchString(t):
			m := adocHead.FindStringSubmatch(t)
			b.WriteString("\n" + strings.Repeat("#", len(m[1])) + " " + adocInline(m[2]) + "\n\n")
		case adocNote.MatchString(t):
			m := adocNote.FindStringSubmatch(t)
			b.WriteString("\n> [!" + m[1] + "] " + adocInline(m[2]) + "\n\n")
		case adocItem.MatchString(t):
			m := adocItem.FindStringSubmatch(t)
			marker := "- "
			if m[1][0] == '.' {
				marker = "1. "
			}
			b.WriteString(strings.Repeat("   ", len(m[1])-1) + marker + adocInline(m[2]) + "\n")
		default:
			b.WriteString(adocInline(t) + "\n")
		}
	}
	if fence != "" {
		b.WriteString("````\n")
	}
	b.WriteString(mdTable(rows))
	return tidy(b.String())
}

var (
	rstDirective = regexp.MustCompile(`^\.\.\s+([\w-]+)::\s*(.*)$`)
	rstLink      = regexp.MustCompile("`([^`<]+?)\\s*<([^>`]+)>`__?")
	rstLiteral   = regexp.MustCompile("``([^`]+)``")
)

func rstInline(s string) string {
	s = rstLink.ReplaceAllString(s, "[$1]($2)")
	return rstLiteral.ReplaceAllString(s, "`$1`")
}

func rstRule(s string) byte {
	s = strings.TrimRight(s, " ")
	if len(s) < 2 || !strings.ContainsRune("=-~^\"'`:.*+#_", rune(s[0])) || strings.Trim(s, s[:1]) != "" {
		return 0
	}
	return s[0]
}

func indented(s string) bool { return strings.HasPrefix(s, " ") || strings.TrimSpace(s) == "" }

// block takes the indented lines from i on, without their common indent.
func rstBlock(lines []string, i int) (body []string, next int) {
	for next = i; next < len(lines) && indented(lines[next]); next++ {
		body = append(body, lines[next])
	}
	indent := -1
	for _, l := range body {
		if n := len(l) - len(strings.TrimLeft(l, " ")); strings.TrimSpace(l) != "" && (indent < 0 || n < indent) {
			indent = n
		}
	}
	for k, l := range body {
		body[k] = l[min(max(indent, 0), len(l)):]
	}
	return body, next
}

func rstMarkdown(src string) string {
	lines := strings.Split(src, "\n")
	var b strings.Builder
	var levels []byte // underline characters in the order first seen
	heading := func(title string, mark byte) {
		level := strings.IndexByte(string(levels), mark)
		if level < 0 {
			level = len(levels)
			levels = append(levels, mark)
		}
		b.WriteString("\n" + strings.Repeat("#", min(level+1, 6)) + " " + rstInline(title) + "\n\n")
	}
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], " ")
		switch {
		case rstRule(line) != 0 && i+2 < len(lines) && rstRule(lines[i+2]) == line[0] && strings.TrimSpace(lines[i+1]) != "":
			heading(strings.TrimSpace(lines[i+1]), line[0]) // over- and underlined
			i += 2
		case line != "" && !indented(line) && i+1 < len(lines) && rstRule(lines[i+1]) != 0 && rstRule(line) == 0:
			heading(line, rstRule(lines[i+1]))
			i++
		case strings.HasPrefix(strings.TrimSpace(line), ".. "):
			m := rstDirective.FindStringSubmatch(strings.TrimSpace(line))
			body, next := rstBlock(lines, i+1)
			i = next - 1
			if m == nil { // a comment or a link target
				continue
			}
			for len(body) > 0 && (strings.HasPrefix(body[0], ":") || strings.TrimSpace(body[0]) == "") {
				body = body[1:] // options
			}
			text := strings.TrimSpace(strings.Join(body, "\n"))
			switch m[1] {
			case "code", "code-block", "sourcecode":
				b.WriteString(fenced(m[2], strings.Join(body, "\n")))
			case "note", "tip", "important", "warning", "caution":
				text = strings.TrimSpace(m[2] + " " + text)
				b.WriteString("\n> [!" + strings.ToUpper(m[1]) + "] " + rstInline(strings.ReplaceAll(text, "\n", "\n> ")) + "\n\n")
			case "image", "figure":
				b.WriteString("\n![image](" + escapeURL(m[2]) + ")\n\n")
			default:
				b.WriteString("\n" + rstInline(text) + "\n\n")
			}
		case strings.HasSuffix(line, "::"):
			if head := strings.TrimSuffix(line, "::"); strings.TrimSpace(head) != "" {
				b.WriteString(rstInline(head) + ":\n")
			}
			body, next := rstBlock(lines, i+1)
			b.WriteString(fenced("", strings.Join(body, "\n")))
			i = next - 1
		case strings.HasPrefix(strings.TrimLeft(line, " "), "#. "):
			b.WriteString(strings.Replace(rstInline(line), "#.", "1.", 1) + "\n")
		default:
			b.WriteString(rstInline(line) + "\n")
		}
	}
	return tidy(b.String())
}

// An MDX component, opening, closing or self-closing, and fragments.
var componentTag = regexp.MustCompile(`</?(?:[A-Z][\w.]*(?:\s+(?:"[^"]*"|'[^']*'|\{[^{}]*\}|[^<>"'{}])*)?)?/?>`)

// showTags marks MDX component tags as code, so they are shown as written instead of dropped as raw HTML.
// It adds no lines. Fenced code and code spans are left alone.
func showTags(src string) string {
	lines := strings.Split(src, "\n")
	fence := ""
	for i, line := range lines {
		t := strings.TrimSpace(line)
		switch {
		case fence != "":
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
			continue
		case strings.HasPrefix(t, "```"), strings.HasPrefix(t, "~~~"):
			fence = t[:3]
			continue
		}
		if !strings.Contains(line, "<") {
			continue
		}
		parts := strings.Split(line, "`")
		for k := 0; k < len(parts); k += 2 { // the odd parts are inside code spans
			parts[k] = componentTag.ReplaceAllStringFunc(parts[k], func(tag string) string {
				if strings.Contains(tag, "`") {
					return tag
				}
				return "`" + tag + "`"
			})
		}
		lines[i] = strings.Join(parts, "`")
		if strings.HasPrefix(t, "<") && strings.HasSuffix(t, ">") && componentTag.MatchString(t) {
			lines[i] += "  " // a tag on its own line keeps it
		}
	}
	return strings.Join(lines, "\n")
}
