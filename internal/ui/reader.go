package ui

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/doc"
)

// How a file is read: the reader's choices for it, moving sideways over wide lines, and the one-line
// prompts for a line number or a filter.

// dataFormat has an outline of keys, whose path can be copied.
var dataFormat = map[string]bool{doc.FormatJSON: true, doc.FormatYAML: true, doc.FormatTOML: true, doc.FormatINI: true, doc.FormatXML: true}

// panStep is how far a wide document moves sideways at a time.
const panStep = 8

// viewOf is how path is read: what the config says for it, then what was changed this session.
func (m *model) viewOf(path string) doc.View {
	if v, ok := m.views[path]; ok {
		return v
	}
	return m.configuredView(path)
}

func (m *model) configuredView(path string) doc.View {
	v := doc.View{Numbers: m.numbers}
	for _, r := range m.rules {
		if r.Matches(path) {
			applyRule(r, &v)
		}
	}
	return v
}

// applyRule puts what a files: entry sets over v.
func applyRule(r config.Rule, v *doc.View) {
	if r.As != "" {
		v.As = r.As
	}
	if r.View != "" {
		v.Source = r.View == "source"
	}
	if r.LineNumbers != nil {
		v.Numbers = *r.LineNumbers
	}
	if r.Header != nil {
		v.NoHeader = !*r.Header
	}
	if d, size := utf8.DecodeRuneInString(r.Delimiter); size > 0 {
		v.Delimiter = d
	}
}

// setView changes how the open file is read and renders it again at the same source line.
func (m *model) setView(change func(*doc.View)) {
	v := m.viewOf(m.doc.Path)
	change(&v)
	m.views[m.doc.Path] = v
	line := m.sourceLine()
	m.open(m.doc.Path, how{keep: true, then: func() { m.scrollTo(m.doc.RenderedLine(line)) }})
}

// sourceLine is the source line at the top of the document.
func (m *model) sourceLine() int {
	if n := m.doc.LineAt(m.top()); n > 0 {
		return n
	}
	return 1
}

// prompt is a one-line question in the status bar.
type prompt struct {
	input textinput.Model
	done  func(string)
}

func (m *model) ask(question, value string, done func(string)) tea.Cmd {
	in := textinput.New()
	in.Prompt = question
	in.SetStyles(styles.Find)
	in.SetValue(value)
	in.SetWidth(max(1, m.w-24))
	m.asking = &prompt{in, done}
	return m.asking.input.Focus()
}

func (m *model) askKey(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			m.asking = nil
			return nil
		case "enter":
			a := m.asking
			m.asking = nil
			a.done(a.input.Value())
			return nil
		}
	}
	var cmd tea.Cmd
	m.asking.input, cmd = m.asking.input.Update(msg)
	return cmd
}

func (m *model) goToLine() tea.Cmd {
	return m.ask(": line ", "", func(s string) {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 1 {
			m.msg = "not a line number: " + s
			return
		}
		m.scrollTo(m.doc.RenderedLine(n))
	})
}

func (m *model) askFilter() tea.Cmd {
	if !m.doc.Filterable() {
		m.msg = "filtering works on code, data and logs: use find here"
		return nil
	}
	return m.ask("& show lines with ", m.viewOf(m.doc.Path).Filter, func(s string) {
		m.setView(func(v *doc.View) { v.Filter = s })
	})
}

// textWidth is the cells a wide document's text has beside its fixed gutter.
func (m *model) textWidth() int { return max(m.docArea().w-m.doc.Gutter, 1) }

// pan moves a wide document sideways: a column at a time in a table, else by panStep.
func (m *model) pan(dir int) {
	if m.doc.Wide == 0 {
		return
	}
	x := m.xoff + dir*panStep
	if stops := m.doc.Stops; len(stops) > 0 {
		i, found := slices.BinarySearch(stops, m.xoff)
		switch {
		case dir > 0 && found:
			i++
		case dir < 0:
			i--
		}
		x = stops[min(max(i, 0), len(stops)-1)]
	}
	m.xoff = max(min(x, m.doc.Wide-m.docArea().w), 0)
}

// showColumns pans so the cells [start, end) of a line are on screen.
func (m *model) showColumns(start, end int) {
	if m.doc.Wide == 0 {
		return
	}
	start, end = start-m.doc.Gutter, end-m.doc.Gutter
	if start < m.xoff || end > m.xoff+m.textWidth() {
		m.xoff = max(min(start-panStep, m.doc.Wide-m.docArea().w), 0)
	}
}

// showMatch scrolls to the current match, sideways too.
func (m *model) showMatch() {
	line := m.matches.Line(m.match)
	m.reveal(line)
	m.matches.EachAt(line, func(j int, s doc.Span) {
		if j == m.match {
			m.showColumns(s.Start, s.End)
		}
	})
}

// lineAt is the document line on screen row y of the document: a table's header stays at the top.
func (m *model) lineAt(y int) int {
	if y >= 0 && y < m.doc.Head {
		return y
	}
	return m.top() + y
}

// posAt is the document position at column x, row y of the document area.
func (m *model) posAt(x, y int) doc.Pos {
	if x >= m.doc.Gutter {
		x += m.xoff
	}
	return doc.Pos{Line: m.lineAt(y), Col: x}
}

// zoomed is what was on screen before one block was focused.
type zoomed struct {
	doc       *doc.Doc
	top, xoff int
	toc       list
}

// zoom shows the block, table or record at the current match, or at the top of the screen, on its own.
func (m *model) zoom() {
	row := m.lineAt(m.doc.Head)
	if m.matches.Count() > 0 {
		row = m.matches.Line(m.match)
	}
	o := doc.Opts{Width: m.docArea().w - 1, Styles: styles}
	f, ok := m.doc.Focus(row, o)
	if !ok {
		m.msg = "nothing to focus here: put a code block, table or record at the top"
		return
	}
	m.zoomed = &zoomed{m.doc, m.top(), m.xoff, m.toc}
	m.clearSearch()
	m.doc, m.toc, m.link, m.selected, m.flash, m.xoff, m.focus = f, newList("focused"), -1, false, nil, 0, docPane
	m.scrollTo(0)
}

func (m *model) unzoom() {
	z := m.zoomed
	m.zoomed = nil
	m.clearSearch()
	m.doc, m.toc, m.xoff, m.link, m.selected, m.flash = z.doc, z.toc, z.xoff, -1, false, nil
	m.scrollTo(z.top)
}

// keyPath is entry i of a data file's outline with the keys above it, such as server.port.
func keyPath(headings []doc.Heading, i int) string {
	path, level := headings[i].Title, headings[i].Level
	for j := i - 1; j >= 0 && level > 1; j-- {
		if headings[j].Level < level {
			path, level = headings[j].Title+"."+path, headings[j].Level
		}
	}
	return path
}

// openFile hands a file to the system's default app; tests swap it out.
var openFile = func(path string) tea.Cmd {
	return func() tea.Msg {
		var c *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			c = exec.Command("open", path)
		case "windows":
			c = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
		default:
			c = exec.Command("xdg-open", path)
		}
		if err := c.Start(); err != nil {
			return BrowserOpenedMsg{filepath.Base(path), err}
		}
		go func() { _ = c.Wait() }()
		return BrowserOpenedMsg{filepath.Base(path), nil}
	}
}
