package doc

import (
	"bytes"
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

// node is n as markdown.
func (c *converter) node(n *html.Node) string {
	switch n.Type {
	case html.TextNode:
		return escapeMarkdown.Replace(spaces.ReplaceAllString(n.Data, " "))
	case html.CommentNode:
		return ""
	}
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Head, atom.Noscript, atom.Template, atom.Svg:
		return ""
	case atom.Pre:
		return fenced(languageOf(n), textOf(n))
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		return codeSpan(oneLine(textOf(n)))
	case atom.Ul, atom.Ol, atom.Menu:
		return c.list(n)
	case atom.Table:
		return c.table(n)
	case atom.Img:
		if alt := attr(n, "alt"); alt != "" {
			return "![" + escapeMarkdown.Replace(oneLine(alt)) + "](" + escapeURL(attr(n, "src")) + ")"
		}
		return ""
	}
	return c.wrap(n, c.children(n))
}

// wrap puts the marks of n around inner, the markdown of what is inside it.
func (c *converter) wrap(n *html.Node, inner string) string {
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		return "\n\n" + heading(int(n.Data[1]-'0')) + oneLine(inner) + "\n\n"
	case atom.P, atom.Div, atom.Section, atom.Article, atom.Main, atom.Header, atom.Footer, atom.Nav, atom.Aside,
		atom.Figure, atom.Figcaption, atom.Details, atom.Summary, atom.Dl, atom.Dt, atom.Dd, atom.Form:
		return "\n\n" + strings.TrimSpace(inner) + "\n\n"
	case atom.Br:
		return "\\\n"
	case atom.Hr:
		return "\n\n---\n\n"
	case atom.A:
		return c.anchor(attr(n, "href"), inner)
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

// anchor is a link to target, or only its text when it leads nowhere or runs a script.
func (c *converter) anchor(target, inner string) string {
	if c.link != nil && target != "" {
		target = c.link(target)
	}
	label := oneLine(inner)
	if target == "" || label == "" || strings.HasPrefix(target, "javascript:") {
		return inner
	}
	return "[" + label + "](" + escapeURL(target) + ")"
}

func (c *converter) list(n *html.Node) string {
	var b strings.Builder
	number, _ := strconv.Atoi(attr(n, "start"))
	number = max(number, 1)
	for li := n.FirstChild; li != nil; li = li.NextSibling {
		if li.DataAtom != atom.Li {
			continue
		}
		marker := "- "
		if n.DataAtom == atom.Ol {
			marker = strconv.Itoa(number) + ". "
			number++
		}
		body := strings.TrimSpace(blankRuns.ReplaceAllString(c.children(li), "\n\n"))
		body = strings.ReplaceAll(body, "\n\n", "\n") // a tight list
		b.WriteString(marker + strings.ReplaceAll(body, "\n", "\n"+strings.Repeat(" ", len(marker))) + "\n")
	}
	return "\n\n" + b.String() + "\n"
}

// languageOf is the language a <pre> says its code is in, as class="language-go" on the <code> inside.
func languageOf(pre *html.Node) string {
	lang := ""
	if code := findElement(pre, atom.Code); code != nil {
		for class := range strings.FieldsSeq(attr(code, "class")) {
			if l, ok := strings.CutPrefix(class, "language-"); ok {
				lang = l
			}
		}
	}
	return lang
}

func codeSpan(code string) string {
	switch {
	case code == "":
		return ""
	case strings.Contains(code, "`"):
		return "`` " + code + " ``"
	}
	return "`" + code + "`"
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
	var a adoc
	for line := range strings.SplitSeq(src, "\n") {
		a.line(line)
	}
	if a.fence != "" {
		a.out.WriteString(adocFence + "\n")
	}
	a.out.WriteString(mdTable(a.rows))
	return tidy(a.out.String())
}

// adocFence is longer than the fences that code in a document is likely to hold.
const adocFence = "````"

// adoc turns AsciiDoc into markdown line by line.
type adoc struct {
	out   strings.Builder
	lang  string // of the next code block
	fence string // the line that ends the open code block, "" outside one
	table bool   // inside a table
	rows  [][]string
}

func (a *adoc) line(line string) {
	t := strings.TrimRight(line, " ")
	switch {
	case a.fence != "" && t == a.fence:
		a.fence = ""
		a.out.WriteString(adocFence + "\n\n")
	case a.fence != "":
		a.out.WriteString(line + "\n")
	case t == "|===":
		if a.table {
			a.out.WriteString(mdTable(a.rows))
			a.rows = nil
		}
		a.table = !a.table
	case a.table:
		a.row(t)
	case strings.HasPrefix(t, "[source"):
		_, lang, _ := strings.Cut(strings.Trim(t, "[]"), ",")
		a.lang, _, _ = strings.Cut(lang, ",")
	case t == "----" || t == "....":
		a.fence = t
		a.out.WriteString("\n" + adocFence + strings.TrimSpace(a.lang) + "\n")
		a.lang = ""
	case strings.HasPrefix(t, "//"), strings.HasPrefix(t, ":") && strings.Count(t, ":") >= 2, strings.HasPrefix(t, "["):
		// comments, attributes and block options
	default:
		a.text(t)
	}
}

// row reads a line inside a table: the cells of a whole row, or one cell of it.
func (a *adoc) row(t string) {
	rest, ok := strings.CutPrefix(t, "|")
	if !ok {
		return
	}
	var cells []string
	for c := range strings.SplitSeq(rest, "|") {
		cells = append(cells, adocInline(strings.TrimSpace(c)))
	}
	if last := len(a.rows) - 1; last > 0 && len(cells) == 1 && len(a.rows[last]) < len(a.rows[0]) {
		a.rows[last] = append(a.rows[last], cells...)
	} else {
		a.rows = append(a.rows, cells)
	}
}

func (a *adoc) text(t string) {
	if m := adocHead.FindStringSubmatch(t); m != nil {
		a.out.WriteString("\n" + heading(len(m[1])) + adocInline(m[2]) + "\n\n")
	} else if m := adocNote.FindStringSubmatch(t); m != nil {
		a.out.WriteString("\n> [!" + m[1] + "] " + adocInline(m[2]) + "\n\n")
	} else if m := adocItem.FindStringSubmatch(t); m != nil {
		marker := "- "
		if m[1][0] == '.' {
			marker = "1. "
		}
		a.out.WriteString(strings.Repeat("   ", len(m[1])-1) + marker + adocInline(m[2]) + "\n")
	} else {
		a.out.WriteString(adocInline(t) + "\n")
	}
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

func rstMarkdown(src string) string {
	r := rst{lines: strings.Split(src, "\n")}
	for r.next < len(r.lines) {
		r.step()
	}
	return tidy(r.out.String())
}

// rst turns reStructuredText into markdown.
type rst struct {
	lines  []string
	next   int // the line to read
	out    strings.Builder
	levels []byte // underline characters in the order first seen: the first is the top level
}

// step reads one line, and the lines that belong to it.
func (r *rst) step() {
	line := strings.TrimRight(r.lines[r.next], " ")
	r.next++
	switch {
	case rstRule(line) != 0 && r.next+1 < len(r.lines) && rstRule(r.lines[r.next+1]) == line[0] && strings.TrimSpace(r.lines[r.next]) != "":
		r.heading(strings.TrimSpace(r.lines[r.next]), line[0]) // over- and underlined
		r.next += 2
	case line != "" && !indented(line) && r.next < len(r.lines) && rstRule(r.lines[r.next]) != 0 && rstRule(line) == 0:
		r.heading(line, rstRule(r.lines[r.next]))
		r.next++
	case strings.HasPrefix(strings.TrimSpace(line), ".. "):
		body := r.block()
		if m := rstDirective.FindStringSubmatch(strings.TrimSpace(line)); m != nil { // else a comment or a link target
			r.directive(m[1], m[2], body)
		}
	case strings.HasSuffix(line, "::"):
		if head := strings.TrimSuffix(line, "::"); strings.TrimSpace(head) != "" {
			r.out.WriteString(rstInline(head) + ":\n")
		}
		r.out.WriteString(fenced("", strings.Join(r.block(), "\n")))
	case strings.HasPrefix(strings.TrimLeft(line, " "), "#. "):
		r.out.WriteString(strings.Replace(rstInline(line), "#.", "1.", 1) + "\n")
	default:
		r.out.WriteString(rstInline(line) + "\n")
	}
}

func (r *rst) heading(title string, mark byte) {
	level := bytes.IndexByte(r.levels, mark)
	if level < 0 {
		level = len(r.levels)
		r.levels = append(r.levels, mark)
	}
	r.out.WriteString("\n" + heading(level+1) + rstInline(title) + "\n\n")
}

func (r *rst) directive(name, arg string, body []string) {
	for len(body) > 0 && (strings.HasPrefix(body[0], ":") || strings.TrimSpace(body[0]) == "") {
		body = body[1:] // options
	}
	text := strings.TrimSpace(strings.Join(body, "\n"))
	switch name {
	case "code", "code-block", "sourcecode":
		r.out.WriteString(fenced(arg, strings.Join(body, "\n")))
	case "note", "tip", "important", "warning", "caution":
		text = strings.TrimSpace(arg + " " + text)
		r.out.WriteString("\n> [!" + strings.ToUpper(name) + "] " + rstInline(strings.ReplaceAll(text, "\n", "\n> ")) + "\n\n")
	case "image", "figure":
		r.out.WriteString("\n![image](" + escapeURL(arg) + ")\n\n")
	default:
		r.out.WriteString("\n" + rstInline(text) + "\n\n")
	}
}

// block takes the indented lines that come next, without the indent they share.
func (r *rst) block() []string {
	var body []string
	indent := -1
	for ; r.next < len(r.lines) && indented(r.lines[r.next]); r.next++ {
		l := r.lines[r.next]
		if n := len(l) - len(strings.TrimLeft(l, " ")); strings.TrimSpace(l) != "" && (indent < 0 || n < indent) {
			indent = n
		}
		body = append(body, l)
	}
	for k, l := range body {
		body[k] = l[min(max(indent, 0), len(l)):]
	}
	return body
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
