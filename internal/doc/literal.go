package doc

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/charmbracelet/x/ansi"
	"go.yaml.in/yaml/v3"

	"github.com/IsMikeTaken/mcat/internal/theme"
)

// Code, data, diffs and logs are shown line by line on the code surface: never wrapped, never cut, with an
// outline for the contents list.

// entry is an outline entry at a line (0-based) of the text shown.
type entry struct {
	line, level int
	title       string
}

// maxOutline keeps a huge data file's contents list usable.
const maxOutline = 2000

// sideBySide is the width from which a diff is set in two columns.
const sideBySide = 140

// loadLines shows src line by line. b is the file as written, for copying.
func (d *Doc) loadLines(ctx context.Context, src string, b []byte, o Opts) error {
	if d.Empty {
		return nil
	}
	shown := src
	if !o.Source { // one-line files are laid out; anything else stays as its author wrote it
		switch d.Format {
		case FormatJSON:
			shown = indentJSON(src)
		case FormatXML:
			shown = indentXML(src)
		}
	}
	d.src = strings.Split(strings.TrimRight(shown, "\n"), "\n")
	if d.Format == FormatDiff && !o.Source && o.Width >= sideBySide && o.Filter == "" {
		d.splitDiff(o)
		return nil
	}
	l := d.list(shown, o)
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.Numbers && l.gutter == nil {
		l.gutter = numbered(len(d.src))
	}
	total := len(l.rows)
	row := d.filter(&l, matching(o.Filter))
	if o.Filter != "" {
		l.label += "  &" + o.Filter + "  " + strconv.Itoa(len(l.rows)) + "/" + strconv.Itoa(total)
	}
	d.frame(l.label, l.rows, l.gutter, o)
	d.Blocks = []Block{{From: 0, To: len(d.Lines), Col: 0, Width: o.Width, Lang: d.Format, Code: strings.TrimRight(string(b), "\n")}}
	if d.Format == FormatCode {
		d.Blocks[0].Lang = strings.Fields(l.label)[0]
	}
	for _, e := range l.outline {
		if e.line >= 0 && e.line < len(row) && row[e.line] >= 0 && len(d.Headings) < maxOutline {
			d.Headings = append(d.Headings, Heading{Level: e.level, Title: e.title, Line: row[e.line], Src: e.line + 1})
		}
	}
	d.finish()
	return nil
}

// listing is a file's lines as they are drawn.
type listing struct {
	label   string
	rows    []string // styled
	gutter  []string // one per row, nil for none
	outline []entry  // by source line
}

// list draws the lines in d.src in the way of the file's format. shown is the same text in one piece.
func (d *Doc) list(shown string, o Opts) listing {
	l := listing{label: d.Format}
	switch {
	case o.Source:
		l.rows, l.gutter = d.src, numbered(len(d.src))
		if d.Format != FormatCode { // for code, the source view is the one without colours
			l.rows = highlighted(d.src, lexers.Match(filepath.Base(d.Path)), o.Styles.Syntax)
		}
	case d.Format == FormatLog:
		l.rows, l.outline = logRows(d.src, &o.Styles)
	case d.Format == FormatJSONL:
		events := make([]string, len(d.src))
		for i, line := range d.src {
			d.src[i] = strings.TrimRight(line, " ")
			events[i] = event(d.src[i])
		}
		l.rows, l.outline = logRows(events, &o.Styles)
	case d.Format == FormatDiff:
		l.rows, l.gutter, l.outline = diffRows(d.src, &o.Styles)
	default:
		lexer := lexers.Match(filepath.Base(d.Path))
		if o.As != "" && o.As != FormatCode { // read as something its name doesn't say
			lexer = lexers.Get(o.As)
		}
		if lexer != nil {
			l.label = strings.ToLower(lexer.Config().Name)
		}
		l.rows = highlighted(d.src, lexer, o.Styles.Syntax)
		l.outline = outlineOf(d.Format, d.Path, shown)
	}
	return l
}

// filter leaves only the rows of l that keep matches, all of them when it is nil, and notes in d.at which
// source line each is. It returns the row of each source line, below the label, or -1 for one left out.
func (d *Doc) filter(l *listing, keep *regexp.Regexp) (row []int) {
	row = make([]int, len(d.src))
	d.at = make([]int, 1, len(l.rows)+1) // the label row comes first
	rows, gutter := l.rows[:0:0], l.gutter[:0:0]
	for i, r := range l.rows {
		if keep != nil && !keep.MatchString(d.src[i]) && !keep.MatchString(ansi.Strip(r)) {
			row[i] = -1
			continue
		}
		row[i] = len(d.at)
		d.at = append(d.at, i+1)
		rows = append(rows, r)
		if l.gutter != nil {
			gutter = append(gutter, l.gutter[i])
		}
	}
	l.rows, l.gutter = rows, gutter
	return row
}

// frame sets rows on the code surface below a label, with the gutter fixed at their left.
func (d *Doc) frame(label string, rows, gutter []string, o Opts) {
	wide := 0
	for _, g := range gutter {
		wide = max(wide, len(g))
	}
	d.Gutter = 2 // the rail and a cell of padding
	if wide > 0 {
		d.Gutter += wide + 1
	}
	longest := 0
	body := make([]string, len(rows))
	for i, r := range rows {
		longest = max(longest, ansi.StringWidth(r))
		if wide > 0 {
			r = o.Styles.Faint.Wrap(strings.Repeat(" ", wide-len(gutter[i]))+gutter[i]) + " " + r
		}
		body[i] = r
	}
	d.Lines = drawn{label: label, body: strings.Join(body, "\n"), uncut: true}.box(o.Width, &o.Styles)
	if full := d.Gutter + longest + 1; full > o.Width {
		d.Wide = full
	}
}

func numbered(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = strconv.Itoa(i + 1)
	}
	return out
}

// matching is the filter as a case-insensitive expression, taken as plain text when it isn't one.
func matching(filter string) *regexp.Regexp {
	if filter == "" {
		return nil
	}
	re, err := regexp.Compile("(?i)" + filter)
	if err != nil {
		re = regexp.MustCompile("(?i)" + regexp.QuoteMeta(filter))
	}
	return re
}

// highlighted colours lines with lexer, or returns them as they are.
func highlighted(lines []string, lexer chroma.Lexer, syntax *chroma.Style) []string {
	out, ok := highlightLexer(strings.Join(lines, "\n"), lexer, syntax)
	if !ok {
		return lines
	}
	rows := strings.Split(strings.TrimRight(out, "\n"), "\n")
	for len(rows) < len(lines) { // trailing blank lines the lexer dropped
		rows = append(rows, "")
	}
	return rows[:len(lines)]
}

var severity = regexp.MustCompile(`(?i)\b(fatal|panic|error|err|warning|warn|info|debug|trace)\b`)

// logRows colours lines by severity; errors and warnings make up the outline.
func logRows(lines []string, st *theme.Styles) (rows []string, outline []entry) {
	rows = make([]string, len(lines))
	for i, line := range lines {
		rows[i] = line
		at := severity.FindStringIndex(line)
		if at == nil {
			continue
		}
		tone, level := st.Faint, 0
		switch strings.ToLower(line[at[0]:at[1]]) {
		case "fatal", "panic", "error", "err":
			tone, level = st.Error, 1
		case "warning", "warn":
			tone, level = st.Warning, 2
		case "info":
			tone = st.Success
		}
		if level > 0 {
			rows[i] = tone.Wrap(line)
			outline = append(outline, entry{i, level, norm(ansi.Truncate(line, 120, "…"))})
		} else {
			rows[i] = line[:at[0]] + tone.Wrap(line[at[0]:at[1]]) + line[at[1]:]
		}
	}
	return rows, outline
}

// event sets one JSON log record as "time LEVEL message key=value …"; anything else stays as it is.
func event(line string) string {
	dec := json.NewDecoder(strings.NewReader(line))
	dec.UseNumber()
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return line
	}
	var at, level, msg, rest []string
	for dec.More() {
		k, err := dec.Token()
		key, _ := k.(string)
		var raw json.RawMessage
		if err != nil || dec.Decode(&raw) != nil {
			return line
		}
		value := string(raw)
		var s string
		if json.Unmarshal(raw, &s) == nil {
			value = clean(strings.ReplaceAll(s, "\n", "⏎"))
		}
		switch strings.ToLower(key) {
		case "time", "ts", "timestamp", "@timestamp":
			at = append(at, value)
		case "level", "severity", "lvl":
			level = append(level, strings.ToUpper(value))
		case "msg", "message":
			msg = append(msg, value)
		default:
			rest = append(rest, clean(key)+"="+value)
		}
	}
	return strings.Join(append(append(append(at, level...), msg...), rest...), " ")
}

var hunkHead = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// diffLine is a line of a unified diff: its kind ('+', '-', ' ', '@' for a hunk, 'f' for a file) and its
// numbers in the old and new file, 0 for none.
type diffLine struct {
	kind             byte
	oldLine, newLine int
}

// diffLines reads a unified diff. The outline has its files, and the hunks below them.
func diffLines(lines []string) (out []diffLine, outline []entry) {
	out = make([]diffLine, len(lines))
	oldLine, newLine := 0, 0 // the numbers of the next line
	inHunk := false
	for i, l := range lines {
		switch {
		case strings.HasPrefix(l, "diff "), !inHunk && isFileHead(l):
			out[i].kind, inHunk = 'f', false
			if name, ok := strings.CutPrefix(l, "+++ "); ok {
				outline = append(outline, entry{i, 1, diffFile(name, lines[max(i-1, 0)])})
			}
		case strings.HasPrefix(l, "@@"):
			out[i].kind, inHunk = '@', true
			if m := hunkHead.FindStringSubmatch(l); m != nil {
				oldLine, _ = strconv.Atoi(m[1])
				newLine, _ = strconv.Atoi(m[2])
			}
			outline = append(outline, entry{i, 2, norm(l)})
		case inHunk && strings.HasPrefix(l, "+"):
			out[i] = diffLine{kind: '+', newLine: newLine}
			newLine++
		case inHunk && strings.HasPrefix(l, "-"):
			out[i] = diffLine{kind: '-', oldLine: oldLine}
			oldLine++
		case inHunk && (strings.HasPrefix(l, " ") || l == ""):
			out[i] = diffLine{kind: ' ', oldLine: oldLine, newLine: newLine}
			oldLine, newLine = oldLine+1, newLine+1
		default:
			out[i].kind, inHunk = 'f', false
		}
	}
	return out, outline
}

// isFileHead reports a line that names a file. Inside a hunk the same marks are a removed or added line.
func isFileHead(l string) bool {
	return strings.HasPrefix(l, "--- ") || strings.HasPrefix(l, "+++ ") || strings.HasPrefix(l, "index ")
}

// diffFile is the name of a file, from its "+++ " line without that mark. before is the line above it, which
// names the old file: the only name a deleted file has.
func diffFile(name, before string) string {
	name, _, _ = strings.Cut(name, "\t") // a time can follow
	if name == "/dev/null" {
		name = strings.TrimPrefix(before, "--- ")
	}
	for _, side := range []string{"a/", "b/"} {
		if path, ok := strings.CutPrefix(name, side); ok {
			return path
		}
	}
	return name
}

func diffTone(kind byte, st *theme.Styles) theme.SGR {
	switch kind {
	case '+':
		return st.Success
	case '-':
		return st.Error
	case '@':
		return st.Status.Mode
	case 'f':
		return st.Section
	}
	return theme.SGR{}
}

func number(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func diffRows(lines []string, st *theme.Styles) (rows, gutter []string, outline []entry) {
	parsed, outline := diffLines(lines)
	wide := 1
	for _, l := range parsed {
		wide = max(wide, len(number(l.oldLine)), len(number(l.newLine)))
	}
	rows, gutter = make([]string, len(lines)), make([]string, len(lines))
	for i, l := range parsed {
		rows[i] = lines[i]
		if tone := diffTone(l.kind, st); tone.On != "" {
			rows[i] = tone.Wrap(lines[i])
		}
		o, n := number(l.oldLine), number(l.newLine)
		gutter[i] = strings.Repeat(" ", wide-len(o)) + o + " " + strings.Repeat(" ", wide-len(n)) + n
	}
	return rows, gutter, outline
}

// splitDiff sets a diff in two columns, removed lines beside the ones that replace them.
func (d *Doc) splitDiff(o Opts) {
	parsed, outline := diffLines(d.src)
	st := &o.Styles
	half := (o.Width - 3) / 2
	side := func(i int, old bool) string {
		if i < 0 {
			return strings.Repeat(" ", half)
		}
		n := parsed[i].newLine
		if old {
			n = parsed[i].oldLine
		}
		num := number(n)
		text := ansi.Truncate(strings.TrimPrefix(d.src[i], string(parsed[i].kind)), half-7, "›")
		cell := string(parsed[i].kind) + text + strings.Repeat(" ", max(half-6-ansi.StringWidth(text), 0))
		if tone := diffTone(parsed[i].kind, st); tone.On != "" {
			cell = tone.Wrap(cell)
		}
		return st.Faint.Wrap(strings.Repeat(" ", max(5-len(num), 0))+num) + " " + cell
	}
	row := make([]int, len(d.src))
	var removed, added []int
	flush := func() {
		for k := range max(len(removed), len(added)) {
			l, r := -1, -1
			if k < len(removed) {
				l = removed[k]
				row[l] = len(d.Lines)
			}
			if k < len(added) {
				r = added[k]
				row[r] = len(d.Lines)
			}
			d.at = append(d.at, max(l, r)+1)
			d.Lines = append(d.Lines, side(l, true)+st.Faint.Wrap(" │ ")+side(r, false))
		}
		removed, added = removed[:0], added[:0]
	}
	for i, l := range parsed {
		switch l.kind {
		case '-':
			if len(added) > 0 {
				flush()
			}
			removed = append(removed, i)
		case '+':
			added = append(added, i)
		default:
			flush()
			row[i] = len(d.Lines)
			d.at = append(d.at, i+1)
			if l.kind == ' ' {
				d.Lines = append(d.Lines, side(i, true)+st.Faint.Wrap(" │ ")+side(i, false))
			} else {
				d.Lines = append(d.Lines, diffTone(l.kind, st).Wrap(ansi.Truncate(d.src[i], o.Width, "›")))
			}
		}
	}
	flush()
	for _, e := range outline {
		d.Headings = append(d.Headings, Heading{Level: e.level, Title: e.title, Line: row[e.line], Src: e.line + 1})
	}
	d.finish()
}

// maxDepth bounds the indentation: deeper nesting would make the spaces dwarf the file, gigabytes of them.
const maxDepth = 32

func indentJSON(src string) string {
	s := strings.TrimSpace(src)
	if strings.Contains(s, "\n") && len(s)/(strings.Count(s, "\n")+1) < 120 {
		return src
	}
	depth := 0
	for _, c := range []byte(s) { // a bracket inside a string counts too: that only leaves the file as it is
		switch c {
		case '{', '[':
			if depth++; depth > maxDepth {
				return src
			}
		case '}', ']':
			depth--
		}
	}
	var b bytes.Buffer
	if json.Indent(&b, []byte(s), "", "  ") != nil {
		return src
	}
	return b.String()
}

// indentXML puts each element of a one-line file on its own line. It splits on "><", so a CDATA section holding it would be broken on screen;
// the source view is exact.
func indentXML(src string) string {
	s := strings.TrimSpace(src)
	if strings.Contains(s, "\n") {
		return src
	}
	var b strings.Builder
	depth := 0
	for i, line := range strings.Split(strings.ReplaceAll(s, "><", ">\n<"), "\n") {
		closes := strings.HasPrefix(line, "</")
		if closes {
			depth = max(depth-1, 0)
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(strings.Repeat("  ", min(depth, maxDepth)) + line)
		if !closes && strings.HasPrefix(line, "<") && !strings.HasPrefix(line, "<?") && !strings.HasPrefix(line, "<!") &&
			!strings.HasSuffix(line, "/>") && !strings.Contains(line, "</") {
			depth++
		}
	}
	return b.String()
}

var (
	tomlTable = regexp.MustCompile(`^\s*\[\[?\s*([^\]]+?)\s*\]\]?`)
	tomlKey   = regexp.MustCompile(`^\s*([\w."'-]+)\s*=`)
	iniKey    = regexp.MustCompile(`^\s*([^#;\s\[=:][^=:]*?)\s*[=:]`)
	envKey    = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_]\w*)=`)
)

// outlineOf lists the keys, sections, elements or declarations of text.
func outlineOf(format, path, text string) []entry {
	switch format {
	case FormatJSON:
		return jsonOutline(text)
	case FormatYAML:
		return yamlOutline(text)
	case FormatXML:
		return xmlOutline(text)
	case FormatTOML:
		return keyOutline(text, tomlTable, tomlKey)
	case FormatINI:
		return keyOutline(text, tomlTable, iniKey)
	case FormatEnv:
		return keyOutline(text, nil, envKey)
	case FormatCode:
		if filepath.Ext(path) == ".go" {
			return goOutline(path, text)
		}
	}
	return nil
}

func keyOutline(text string, section, key *regexp.Regexp) (out []entry) {
	level, quoted := 1, false
	for i, line := range strings.Split(text, "\n") {
		if was := quoted; strings.Count(line, `"""`)%2 == 1 {
			quoted = !quoted
			if was {
				continue
			}
		} else if was {
			continue
		}
		if section != nil {
			if m := section.FindStringSubmatch(line); m != nil {
				out, level = append(out, entry{i, 1, m[1]}), 2
				continue
			}
		}
		if m := key.FindStringSubmatch(line); m != nil {
			out = append(out, entry{i, level, m[1]})
		}
	}
	return out
}

// lineCounter turns byte offsets that only grow into line numbers.
func lineCounter(text string) func(int) int {
	line, at := 0, 0
	return func(offset int) int {
		offset = min(offset, len(text))
		line += strings.Count(text[at:offset], "\n")
		at = offset
		return line
	}
}

func jsonOutline(text string) (out []entry) {
	dec := json.NewDecoder(strings.NewReader(text))
	lineAt := lineCounter(text)
	var object []bool // per open value: is it an object
	key := false      // the next string is a key
	for len(out) < maxOutline {
		t, err := dec.Token()
		if err != nil {
			break
		}
		switch t {
		case json.Delim('{'), json.Delim('['):
			object = append(object, t == json.Delim('{'))
			key = t == json.Delim('{')
			continue
		case json.Delim('}'), json.Delim(']'):
			object = object[:len(object)-1]
		default:
			if key {
				name, _ := t.(string)
				out = append(out, entry{lineAt(int(dec.InputOffset())), len(object), clean(name)})
				key = false
				continue
			}
		}
		key = len(object) > 0 && object[len(object)-1]
	}
	return out
}

func yamlOutline(text string) (out []entry) {
	dec := yaml.NewDecoder(strings.NewReader(text))
	var walk func(*yaml.Node, int)
	walk = func(n *yaml.Node, depth int) {
		switch n.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content) && len(out) < maxOutline; i += 2 {
				out = append(out, entry{n.Content[i].Line - 1, depth, clean(n.Content[i].Value)})
				walk(n.Content[i+1], depth+1)
			}
		case yaml.DocumentNode, yaml.SequenceNode:
			for _, c := range n.Content {
				walk(c, depth)
			}
		}
	}
	for {
		var n yaml.Node
		if dec.Decode(&n) != nil {
			return out
		}
		walk(&n, 1)
	}
}

func xmlOutline(text string) (out []entry) {
	dec := xml.NewDecoder(strings.NewReader(text))
	dec.Strict = false
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	lineAt := lineCounter(text)
	depth := 0
	for len(out) < maxOutline {
		start := int(dec.InputOffset())
		t, err := dec.Token()
		if err != nil {
			break
		}
		switch t := t.(type) {
		case xml.StartElement:
			depth++
			title := t.Name.Local
			if i := slices.IndexFunc(t.Attr, func(a xml.Attr) bool { return a.Name.Local == "id" || a.Name.Local == "name" }); i >= 0 {
				title += " " + t.Attr[i].Value
			}
			line := lineAt(start)
			if depth <= 4 {
				out = append(out, entry{line, depth, norm(clean(title))})
			}
		case xml.EndElement:
			depth--
		}
	}
	return out
}

func goOutline(path, text string) (out []entry) {
	fset := token.NewFileSet()
	f, _ := parser.ParseFile(fset, path, text, parser.SkipObjectResolution) // a partial tree is still an outline
	if f == nil {
		return nil
	}
	add := func(pos token.Pos, level int, title string) {
		if pos.IsValid() {
			out = append(out, entry{fset.Position(pos).Line - 1, level, title})
		}
	}
	for _, decl := range f.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			name := decl.Name.Name
			if decl.Recv != nil && len(decl.Recv.List) > 0 {
				t := decl.Recv.List[0].Type
				if star, ok := t.(*ast.StarExpr); ok {
					t = star.X
				}
				if id, ok := t.(*ast.Ident); ok {
					name = id.Name + "." + name
				}
			}
			add(decl.Pos(), 2, "func "+name)
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				if t, ok := spec.(*ast.TypeSpec); ok {
					add(t.Pos(), 1, "type "+t.Name.Name)
				}
			}
		}
	}
	return out
}

// LineAt is the source line shown on a rendered row, 0 when it isn't known. Rendered markdown knows it only
// for headings, so there it is the line of the heading above.
func (d *Doc) LineAt(row int) int {
	if d.at != nil {
		if row >= 0 && row < len(d.at) {
			return d.at[row]
		}
		return 0
	}
	line := 0
	for _, h := range d.Headings {
		if h.Line <= row {
			line = h.Src
		}
	}
	return line
}

// Filterable reports whether the lines are shown one for one, so that they can be filtered.
func (d *Doc) Filterable() bool { return d.at != nil }
