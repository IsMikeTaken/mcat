package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/doc"
	"github.com/IsMikeTaken/mcat/internal/keys"
	"github.com/IsMikeTaken/mcat/internal/theme"
)

const (
	sidePad  = 1  // columns inside each side of a sidebar section
	minTreeW = 16 // as narrow as the sidebar can be resized
	minDocW  = 48 // the sidebar narrows before the document gets narrower than this
	minW     = 40 // below this size there is no room for mcat: it says so instead
	minH     = 10
)

// footH is the rows under the panes: the status bar, and the key hints when the terminal is tall enough.
func (m *model) footH() int {
	if m.h < 24 {
		return 1
	}
	return 2
}

// tint reports whether the status bar may be painted: the terminal told us its background, and the
// theme was made for that kind of background.
func (m *model) tint() bool {
	return m.bgKnown && m.theme.IsLight() != m.bgDark
}

// paneFrame uses the same edges for its title, body and closing rule.
type paneFrame struct {
	edge    theme.SGR
	focused bool
}

func (m *model) paneFrame(p pane) paneFrame {
	return m.frameForFocus(m.focus == p)
}

func (m *model) frameForFocus(focused bool) paneFrame {
	edge := styles.Pane.Edge
	if focused && !m.blurred {
		edge = styles.Accent
	}
	return paneFrame{edge, focused}
}

func (f paneFrame) top(label string, width int) string {
	title := " " + ansi.Truncate(label, width-6, "…") + " "
	if f.focused {
		title = "▌" + title[1:]
	}
	free := width - lipgloss.Width(title) - 2
	left := free / 2
	return f.edge.Wrap("╭"+strings.Repeat("─", left)) + f.edge.Wrap(title) + f.edge.Wrap(strings.Repeat("─", free-left)+"╮")
}

func (f paneFrame) bottom(width int) string {
	return f.edge.Wrap("╰" + strings.Repeat("─", width-2) + "╯")
}

// sectionHeading separates stacked groups without spending an extra terminal row.
func sectionHeading(label string, w int) string {
	if room := w - lipgloss.Width(label) - 2; room > 0 {
		label += " " + styles.Pane.HeadingRule.Wrap(strings.Repeat("─", room))
	}
	return pad(label, w)
}

// crumbs is the document's path as a header: folders muted, the file in the text colour.
func (m *model) crumbs() string {
	parts := strings.Split(filepath.ToSlash(m.title()), "/")
	for i, p := range parts[:len(parts)-1] {
		parts[i] = styles.Pane.Crumb.Wrap(p)
	}
	parts[len(parts)-1] = styles.Pane.CrumbEnd.Wrap(parts[len(parts)-1])
	return strings.Join(parts, styles.Pane.Crumb.Wrap(" › "))
}

// section draws a sidebar section: its header, then rows from a list, each r.w wide.
type sidebarList interface {
	top() int
	count() int
	at(int) int
	view(int, int, bool, int) []string
}

func (m *model) section(name string, l sidebarList, r rect, focused bool) []string {
	in := r.inner()
	count := len(m.paths)
	if name == "contents" {
		count = len(m.doc.Headings)
	}
	frame := m.frameForFocus(focused)
	label := fmt.Sprintf("%s · %d", name, count)
	if m.sidebar == "tabs" { // both names, the one shown first in its place
		if name == "files" {
			label += " │ " + styles.Muted.Wrap("contents")
		} else {
			label = styles.Muted.Wrap("files") + " │ " + label
		}
	}
	out := []string{frame.top(label, r.w)}
	rail := frame.edge.Wrap("│")
	if o := m.outline; name == "contents" && o != nil && in.h > 0 {
		out[0] = frame.top(fmt.Sprintf("contents · %d/%d", len(o.hits), count), r.w)
		out = append(out, rail+pad(m.jumpIn.View(), in.w)+theme.Reset+rail)
		in.y++
		in.h--
		l = &o.rows
	}
	hover := -1
	if m.ptrIn && in.has(m.ptr.Col, m.ptr.Line) {
		hover = l.at(m.ptr.Line - in.y)
	}
	bar := scrollbar(l.top(), l.count(), in.h)
	for i, row := range l.view(in.h, in.w, focused, hover) {
		edge := rail
		if bar[i] {
			edge = styles.Pane.Thumb
		}
		out = append(out, rail+row+theme.Reset+edge)
	}
	return append(out, frame.bottom(r.w))
}

func (m *model) view() string {
	if m.doc == nil { // the first file is still rendering, or failed to
		note := "rendering…"
		if m.msg != "" {
			note = m.msg
		} else if m.fg != nil {
			note = m.loading()
		}
		return pad(" "+note, m.w)
	}
	if m.w < minW || m.h < minH {
		return m.tooSmall()
	}
	files, toc, d := m.layout()
	body := m.docPane(d)
	if files.w+toc.w > 0 {
		m.addSidebar(body, files, toc)
	}
	if m.flash != nil && m.copyPopup { // over the document's top-right corner, without dimming it
		area := m.docArea()
		box := m.boxed("copied", []string{m.flashNote}, min(m.w, ansi.StringWidth(m.flashNote)+6))
		drawLayer(body, box, max(area.x+area.w-lipgloss.Width(box), 0), area.y, m.w)
	}
	if box := m.openBox(); box != "" {
		m.overlay(body, box)
	}
	out := strings.Join(body, "\n") + "\n" + m.status()
	if m.footH() == 2 {
		out += "\n" + m.hints[m.context()]
	}
	return out
}

// openBox draws what is open over the screen, "" for nothing.
func (m *model) openBox() string {
	switch {
	case len(m.orphans) > 0:
		return m.orphanBox()
	case m.showHelp:
		return m.helpBox()
	case m.picking:
		return m.pickerBox()
	case m.linting:
		return m.lintBox()
	case m.listing:
		return m.linksBox()
	case m.jumping:
		return m.jumpBox()
	case m.chooser != nil:
		return m.chooserBox()
	}
	return ""
}

// docPane draws the document in d: its path, then its lines at the reading width, with the scrollbar on
// the right.
func (m *model) docPane(d rect) []string {
	area := m.docArea()
	frame := m.paneFrame(docPane)
	rail := frame.edge.Wrap("│")
	right := strings.Repeat(" ", max(d.x+d.w-1-(area.x+area.w), 0))
	title := m.crumbs()
	if len(m.doc.Lines) > area.h {
		title += styles.Muted.Wrap(fmt.Sprintf(" · %d%%", m.readPercent()))
	}
	body := make([]string, d.h)
	body[0] = frame.top(title, d.w)
	for r := 1; r < d.h; r++ {
		body[r] = rail + strings.Repeat(" ", d.w-2) + rail
	}
	bar := scrollbar(m.top(), len(m.doc.Lines), area.h)
	marks := m.marginMarks(area.h)
	room := area.x - d.x - 1 // cells between the frame and the text
	for r := range area.h {
		margin := strings.Repeat(" ", room)
		if mark := marks[r]; mark != "" && len(mark) < room {
			margin = strings.Repeat(" ", room-1-len(mark)) + styles.Muted.Wrap(mark+" ")
		}
		row := m.docRow(m.lineAt(r), area.w)
		if m.doc.Empty && r == area.h/2 {
			row = styles.Muted.Wrap(pad(strings.Repeat(" ", max(area.w-18, 0)/2)+"This file is empty", area.w))
		}
		edge := rail
		if bar[r] {
			edge = styles.Pane.Thumb
		}
		body[area.y-d.y+r] = rail + margin + row + theme.Reset + right + edge
	}
	body[d.h-1] = frame.bottom(d.w)
	return body
}

// marginMarks are the marks left of the h rows on screen: # beside a heading, and line numbers beside code.
func (m *model) marginMarks(h int) []string {
	marks := make([]string, h)
	headings, blocks, top := m.doc.Headings, m.doc.Blocks, m.top()
	head := sort.Search(len(headings), func(i int) bool { return headings[i].Line >= top })
	block := sort.Search(len(blocks), func(i int) bool { return blocks[i].To > top })
	for r := range marks {
		line := m.lineAt(r)
		if head < len(headings) && headings[head].Line == line {
			marks[r] = "#"
			head++
		}
		for block < len(blocks) && blocks[block].To <= line {
			block++
		}
		if block == len(blocks) || m.doc.Filterable() { // shown line by line, the lines carry their own numbers
			continue
		}
		if b := blocks[block]; line > b.From && !strings.HasPrefix(b.Lang, "mermaid") {
			marks[r] = strconv.Itoa(line - b.From)
		}
	}
	return marks
}

// addSidebar sets the file list and the contents beside the document, or over it on a narrow terminal.
func (m *model) addSidebar(body []string, files, toc rect) {
	var side []string
	if files.w > 0 {
		side = m.section("files", &m.files, files, m.focus == filesPane)
	}
	if toc.w > 0 {
		side = append(side, m.section("contents", &m.toc, toc, m.focus == tocPane)...)
	}
	switch {
	case m.w < minSideW:
		drawLayer(body, strings.Join(side, "\n"), m.side().x, 0, m.w)
	case m.sidebar == "right":
		for r := range body {
			body[r] += " " + side[r]
		}
	default:
		for r := range body {
			body[r] = side[r] + " " + body[r]
		}
	}
}

// tooSmall fills the screen with a note on the size mcat needs.
func (m *model) tooSmall() string {
	msg := []string{
		styles.Accent.Wrap("mcat needs a bigger terminal"),
		fmt.Sprintf("at least %d×%d, this one is %d×%d", minW, minH, m.w, m.h),
		styles.Muted.Wrap("q quits"),
	}
	rows := make([]string, max(m.h, 1))
	top := max((len(rows)-len(msg))/2, 0)
	for i := range rows {
		line := ""
		if j := i - top; j >= 0 && j < len(msg) {
			line = strings.Repeat(" ", max((m.w-lipgloss.Width(msg[j]))/2, 0)) + msg[j]
		}
		rows[i] = pad(line, m.w)
	}
	return strings.Join(rows, "\n")
}

// overlay dims the body and sets box over its centre, so the box is all that stands out.
type overlayCache struct {
	box                  string
	width                int
	background, composed []string
}

func (m *model) overlay(body []string, box string) {
	c := &m.dialogCache
	if m.picking {
		_, _, d := m.layout()
		w, h := lipgloss.Size(box)
		if d.w >= w+4 && d.h >= h+4 {
			m.themeFilter.x, m.themeFilter.y = m.w-w-2, d.h-h-2
		} else {
			m.themeFilter.x, m.themeFilter.y = max((m.w-w)/2, 0), max((len(body)-h)/2, 0)
		}
	}
	if c.width == m.w && c.box == box && slices.Equal(c.background, body) {
		copy(body, c.composed)
		return
	}
	c.background = append(c.background[:0], body...)
	if m.picking {
		drawLayer(body, box, m.themeFilter.x, m.themeFilter.y, m.w)
	} else {
		overlayOn(body, box, m.w)
	}
	c.width, c.box = m.w, box
	c.composed = append(c.composed[:0], body...)
}

// overlayOn centres box over body, w cells wide, and dims what is around it.
func overlayOn(body []string, box string, w int) {
	for i, row := range body {
		body[i] = styles.Overlay.Scrim + ansi.Strip(row) + theme.Reset
	}
	centerLayer(body, box, w)
}

func centerLayer(body []string, box string, w int) {
	drawLayer(body, box, max((w-lipgloss.Width(box))/2, 0), max((len(body)-lipgloss.Height(box))/2, 0), w)
}

func drawLayer(body []string, box string, x, y, w int) {
	base := lipgloss.NewLayer(strings.Join(body, "\n"))
	panel := lipgloss.NewLayer(box).X(x).Y(y).Z(1)
	lines := strings.Split(lipgloss.NewCompositor(base, panel).Render(), "\n")
	for i := range body {
		if i < len(lines) {
			body[i] = pad(lines[i], w)
		}
	}
}

// boxed frames lines in a rounded accent box w cells wide, titled, with a blank line and two columns of
// padding inside. Lines are cut or padded to fit.
func (m *model) boxed(title string, lines []string, w int) string {
	e, inner := styles.Overlay.Edge, max(w-6, 1)
	t := styles.Overlay.Title.Wrap(" " + ansi.Truncate(title, max(w-8, 1), "…") + " ")
	out := make([]string, 0, len(lines)+4)
	out = append(out, e.Wrap("╭─")+t+e.Wrap(strings.Repeat("─", max(w-3-lipgloss.Width(t), 0))+"╮"))
	blank := e.Wrap("│") + strings.Repeat(" ", w-2) + e.Wrap("│")
	out = append(out, blank)
	for _, l := range lines {
		out = append(out, e.Wrap("│")+"  "+pad(l, inner)+theme.Reset+"  "+e.Wrap("│"))
	}
	out = append(out, blank, e.Wrap("╰"+strings.Repeat("─", w-2)+"╯"))
	return styles.Overlay.Panel.Paint(strings.Join(out, "\n"), w)
}

// status is the status bar: the mode, then the heading being read or a message, then matches and how
// far through the document the view is. The file's path is the document's header.
func (m *model) status() string {
	c, bar := m.context(), styles.Status
	mode := bar.Mode.Wrap(" " + contextNames[c] + " ")
	right := ""
	switch {
	case m.findJob != nil:
		right = styles.Muted.Wrap(" searching…")
	case m.matches.Count() > 0:
		right = bar.Bar.Wrap(fmt.Sprintf("%d/%d", m.match+1, m.matches.Count())) + bar.Dim.Wrap(" matches")
	case m.find.Value() != "":
		right = styles.Error.Wrap("no matches")
	}
	if c == ctxFind {
		right += bar.Bar.Wrap(" ")
		fill := max(m.w-lipgloss.Width(mode)-lipgloss.Width(right), 0)
		input := m.find
		input.SetWidth(max(1, fill-lipgloss.Width(input.Prompt)-1))
		return mode + pad(input.View(), fill) + right
	}
	if c == ctxAsk {
		return mode + pad(m.asking.input.View(), max(m.w-lipgloss.Width(mode), 0))
	}
	if c == ctxChoose {
		if in := m.chooser.input; in != nil {
			return mode + pad(in.View(), max(m.w-lipgloss.Width(mode), 0))
		}
		return mode + pad(" "+m.msg, max(m.w-lipgloss.Width(mode), 0))
	}
	if c == ctxJump {
		return mode + pad(m.jumpIn.View(), max(m.w-lipgloss.Width(mode), 0))
	}
	left := ""
	if m.toc.mark >= 0 && m.toc.mark < len(m.doc.Headings) {
		left = bar.Dim.Wrap(" § " + m.doc.Headings[m.toc.mark].Title)
	}
	switch {
	case m.msg != "":
		left = " " + m.msg
	case m.doc.Limited:
		left = bar.Bar.Wrap(" " + fmt.Sprintf("plain text mode: over the %d MiB render limit · %s renders it", doc.RenderLimit>>20, keys.First(m.keys.Global.Render)))
	}
	if m.fg != nil && m.fg.slow {
		left += "  " + m.loading()
	}

	if right != "" {
		right += bar.Dim.Wrap(" ·")
	}
	right += bar.Bar.Wrap(fmt.Sprintf(" %d lines ", len(m.doc.Lines)))

	fill := max(m.w-lipgloss.Width(mode)-lipgloss.Width(right), 0)
	left = ansi.Truncate(left, fill, "…")
	return mode + left + bar.Bar.Wrap(strings.Repeat(" ", fill-lipgloss.Width(left))) + right
}

func (m *model) readPercent() int {
	if end := len(m.doc.Lines) - m.viewH(); end > 0 {
		return m.top() * 100 / end
	}
	return 100
}

// helpW and helpH are the room the ? screen has inside its box: border, padding and a margin.
func (m *model) helpW() int { return min(max(m.w-10, 20), 132) }
func (m *model) helpH() int { return max(m.h-8, 1) }

// helpBox shows the keys by section, scrolled to helpTop when they don't all fit.
func (m *model) helpBox() string {
	w := 0
	for _, l := range m.fullHelp {
		w = max(w, ansi.StringWidth(l))
	}
	end := min(m.helpView.YOffset()+m.helpH(), len(m.fullHelp))
	title := m.helpTitle()
	if len(m.fullHelp) > m.helpH() {
		title += fmt.Sprintf(" · %d–%d of %d, ↑↓ scroll", m.helpView.YOffset()+1, end, len(m.fullHelp))
	}
	return m.boxed(title, strings.Split(m.helpView.View(), "\n"), min(max(w, lipgloss.Width(title)+4)+6, m.w))
}

// window is the part of rows, at most h long, that keeps cur in view, and where it starts.
func window[T any](rows []T, cur, h int) ([]T, int) {
	h = max(min(h, len(rows)), 0)
	top := max(min(cur-h/2, len(rows)-h), 0)
	return rows[top : top+h], top
}

type pickerPanel struct {
	title                   string
	width                   int
	headers                 []string
	rows                    [][]string
	widths                  []int
	lines                   []string
	top, height, cursor     int
	detailOffset, detailMax int
}

// tableBox shows rows as a table with a header, the cursor row highlighted, scrolled to keep it in view.
// Column widths come from all the rows, not just those on screen, so columns stay put while scrolling;
// the last column takes the room that is left.
func (m *model) tableBox(title string, headers []string, rows [][]string, cur, w int) string {
	p := &m.panel
	if p.title != title || p.width != w || p.rows == nil {
		*p = pickerPanel{title: title, width: w, headers: headers, rows: rows, widths: m.columnWidths(headers, rows, w-6)}
	}
	rows = p.rows
	win, top := window(rows, cur, max(m.h-8-m.detailHeight(), 1)) // the box adds 6 rows: border, padding, header and its rule
	if p.lines == nil || p.top != top || p.height != len(win) || p.cursor != cur {
		if p.cursor != cur {
			p.detailOffset = 0
		}
		p.lines = tableLines(p.headers, p.widths, win, cur-top)
		p.top, p.height, p.cursor = top, len(win), cur
	}
	lines := slices.Clone(p.lines)
	if r := m.overlayRow(len(rows), cur, m.ptr.Col, m.ptr.Line); m.ptrIn && r >= 0 && r != cur { // the row under the pointer
		lines[2+r-top] = styles.List.CursorBlur.Wrap(ansi.Strip(lines[2+r-top]))
	}
	if h := m.detailHeight(); h > 0 && len(rows) > 0 {
		lines = append(lines, m.detailLines(rows[cur], w-6, h)...)
	}
	return m.boxed(fmt.Sprintf("%s %d/%d", title, min(cur+1, len(rows)), len(rows)), lines, w)
}

// columnWidths are the widths of a table's columns within inner cells. The table pads each by two more.
func (m *model) columnWidths(headers []string, rows [][]string, inner int) []int {
	widths := make([]int, len(headers))
	last := len(widths) - 1
	for c := range last {
		widths[c] = ansi.StringWidth(headers[c])
		for _, r := range rows {
			widths[c] = max(widths[c], ansi.StringWidth(r[c]))
		}
	}
	if m.linting {
		widths[0] = min(widths[0], 6)
		widths[1] = min(widths[1], max(4, (inner-6)/3))
	}
	widths[last] = inner - 2
	for c := range last {
		widths[last] -= widths[c] + 2
	}
	widths[last] = max(widths[last], 1)
	return widths
}

// detailLines shows the chosen row's last column in full below the table, h rows high. A longer text
// scrolls with shift and the arrows.
func (m *model) detailLines(row []string, width, h int) []string {
	p, text := &m.panel, row[len(row)-1]
	draw := styles.Muted.Wrap
	var lines []string
	if m.linting {
		lines = append(lines, sectionHeading(styles.Accent.Wrap("Line "+row[0]), width))
		text = row[1] + " · " + text
		width -= 2
		h--
		draw = func(s string) string { return styles.Accent.Wrap("│ ") + styles.Text.Wrap(s) }
	}
	detail := strings.Split(ansi.Wrap(text, width, ""), "\n")
	p.detailMax = max(0, len(detail)-h)
	p.detailOffset = min(p.detailOffset, p.detailMax)
	for i := range h {
		line := ""
		if i+p.detailOffset < len(detail) {
			line = detail[i+p.detailOffset]
		}
		if i == h-1 && p.detailOffset < p.detailMax {
			line = ansi.Truncate(line, width-1, "") + "…"
		}
		lines = append(lines, draw(line))
	}
	return lines
}

// tableLines lays rows out as a bubbles table: a header with a rule under it, then the rows with the one at
// cur selected. widths are the columns' widths, each followed by two cells of padding. The caller picks the
// rows in view (window), so the overlay's scrollbar and title count stay its own.
func tableLines(headers []string, widths []int, rows [][]string, cur int) []string {
	cols, w := make([]table.Column, len(headers)), 0
	for i, h := range headers {
		cols[i] = table.Column{Title: h, Width: widths[i]}
		w += widths[i] + 2
	}
	trs := make([]table.Row, len(rows))
	for i, r := range rows {
		trs[i] = r
	}
	t := table.New(table.WithColumns(cols), table.WithRows(trs), table.WithStyles(styles.Grid), table.WithFocused(true), table.WithWidth(w))
	t.SetHeight(len(rows) + 2) // the header and its rule
	t.SetCursor(cur)
	return strings.Split(t.View(), "\n")
}

// linksBox lists the document's links: their text and where they go.
func (m *model) linksBox() string {
	title := "Links · " + filepath.Base(m.doc.Path)
	if p := &m.panel; p.rows != nil && p.title == title && p.width == min(m.w-4, 100) {
		return m.tableBox(title, p.headers, p.rows, m.linkCur, p.width)
	}
	w := min(m.w-4, 100)
	headers := []string{"Text", "Target"}
	showKind := w >= 80
	if showKind {
		headers = []string{"Kind", "Text", "Target"}
	}
	rows := make([][]string, len(m.doc.Links))
	for i, l := range m.doc.Links {
		text := strings.TrimSpace(ansi.Cut(m.doc.Plain[l.Line], l.Start, l.End))
		if j := strings.LastIndex(text, " "); j > 0 && strings.Contains(text[j:], strings.TrimLeft(l.Target, "./")) {
			text = text[:j] // glamour prints the URL after the text; the target column shows it
		}
		kind := "file"
		if doc.IsExternal(l.Target) {
			kind = "web"
		} else if strings.HasPrefix(l.Target, "#") {
			kind = "heading"
		}
		rows[i] = []string{ansi.Truncate(text, min(34, (w-6)/3), "…"), l.Target}
		if showKind {
			rows[i] = append([]string{kind}, rows[i]...)
		}
	}
	return m.tableBox(title, headers, rows, m.linkCur, w)
}

// jumpBox lists the headings that match the filter, indented by level, with their source lines.
func (m *model) jumpBox() string {
	title := "Headings · " + filepath.Base(m.doc.Path)
	if p := &m.panel; p.rows != nil && p.title == title && p.width == min(m.w-4, 80) {
		return m.tableBox(title, p.headers, p.rows, m.jumpCur, p.width)
	}
	rows := make([][]string, len(m.jumpHits))
	for i, j := range m.jumpHits {
		h := m.doc.Headings[j]
		rows[i] = []string{strconv.Itoa(h.Src), strings.Repeat("  ", h.Level-1) + h.Title}
	}
	return m.tableBox(title, []string{"Line", "Heading"}, rows, m.jumpCur, min(m.w-4, 80))
}

// lintBox lists the lint issues of the open file.
func (m *model) lintBox() string {
	title := "Lint · " + filepath.Base(m.doc.Path)
	if p := &m.panel; p.rows != nil && p.title == title && p.width == min(m.w-4, 110) {
		return m.tableBox(title, p.headers, p.rows, m.lintCur, p.width)
	}
	rows := make([][]string, len(m.issues))
	for i, is := range m.issues {
		rows[i] = []string{strconv.Itoa(is.Line), is.Rule, is.Text}
	}
	return m.tableBox(title, []string{"Line", "Rule", "Finding"}, rows, m.lintCur, min(m.w-4, 110))
}

// orphanBox asks whether to remove the themes the config names or keeps that can't be shown.
func (m *model) orphanBox() string {
	lines := []string{styles.Text.Wrap("Your config names themes that don't exist, or copy one that doesn't:"), ""}
	for _, o := range m.orphans {
		lines = append(lines, styles.Warning.Wrap("• ")+styles.Muted.Wrap(o.String()))
	}
	prompt := m.missingThemePrompt()
	prompt.WithWidth(min(84, m.w) - 6)
	lines = append(lines, prompt.View())
	lines = append(lines, "", styles.Accent.Wrap("y")+styles.Muted.Wrap(" remove them for good   ")+styles.Accent.Wrap("n")+styles.Muted.Wrap(" keep them (asked again next time)"))
	return m.boxed("Missing themes", lines, min(84, m.w))
}

var groupNames = [3]string{"Dark", "Light", "Custom"}

// pickerBox shows the picker's group tabs over the themes of the current group, each with its colours.
// The theme under the cursor is already applied. The box keeps one height as groups change.
func (m *model) pickerBox() string {
	groups := m.groups
	groups[m.pickGroup] = m.themeFilter.names(groups[m.pickGroup])
	return m.themeBox(groups, &m.themeFilter, m.swatches, m.pickGroup, m.pickCur, "Theme", min(84, m.w), max(m.h-12, 3))
}

// themeBox draws theme groups as tabs over the themes of group g, cursor on cur, at most h rows of themes.
// The theme picker and the config editor's theme popup share it.
func (m *model) themeBox(groups [3][]string, filter *themeFilter, swatches map[string]string, g, cur int, title string, w, h int) string {
	nameW, most := 12, 0
	for _, group := range groups {
		most = max(most, len(group))
		for _, name := range group {
			nameW = max(nameW, lipgloss.Width(name))
		}
	}
	nameW = min(nameW, 22, w-20)
	tabs := themeTabs(g, h >= 8)
	h = max(1, min(most, h-(len(tabs.rows)-1)))
	list := groups[g]
	label := filter.label()
	var win []string
	switch {
	case len(list) > 0:
		win = filter.rows(list, swatches, nameW, h, cur)
	case label != "":
		win = []string{styles.Muted.Wrap("No matching themes")}
	default:
		win = []string{styles.Muted.Wrap("No custom themes yet. Add a file to"), styles.Muted.Wrap(config.TildePath(config.ThemesDir([]string{config.Path()})) + " with from:")}
	}
	for len(win) < h {
		win = append(win, "")
	}
	if w >= 70 && len(list) > 0 && len(win) >= 3 {
		win = besideSample(win, list[cur], nameW+18, h)
	}
	if label == "" {
		label = styles.Muted.Wrap("/ filter themes")
	}
	title = fmt.Sprintf("%s · %s %d/%d", title, strings.ToLower(groupNames[g]), min(cur+1, len(list)), len(list))
	content := append(append(tabs.rows, label), win...)
	reader := m.picking && filter == &m.themeFilter
	actions := reader && m.h >= 16
	if actions {
		button := styles.Overlay.ActiveTab
		if len(list) == 0 {
			button = styles.Faint
		}
		content = append(content, "", button.Wrap(applyButton)+" "+styles.Overlay.Shortcut.Wrap(cancelButton))
	}
	box := m.boxed(title, content, min(w, max(48, nameW+54)))
	if !reader {
		return box
	}
	targets := clickTargets{lines: strings.Split(box, "\n"), layers: []*lipgloss.Layer{lipgloss.NewLayer(box)}}
	targets.addTabs(tabs)
	if len(list) > 0 {
		first := filter.list.Paginator.Page * filter.list.Paginator.PerPage
		for i := 0; i < h && first+i < len(list); i++ {
			targets.add("theme/"+list[first+i], 3, 3+len(tabs.rows)+i, min(nameW+18, lipgloss.Width(box)-6), 1)
		}
	}
	if actions {
		y := 1 + len(content)
		targets.add("action/apply", 3, y, len(applyButton), 1)
		targets.add("action/cancel", 4+len(applyButton), y, len(cancelButton), 1)
	}
	filter.layers = lipgloss.NewCompositor(targets.layers...)
	return filter.layers.Render()
}

// The buttons below the theme picker.
const (
	applyButton  = " Apply "
	cancelButton = " Cancel "
)

// tabRow is the theme groups' tabs: each tab, the cells between two of them, and the rows they make.
type tabRow struct {
	tabs []string
	gap  int
	rows []string
}

// themeTabs draws the group names with group g active, as boxes when there is room for them.
func themeTabs(g int, boxes bool) tabRow {
	tabs := make([]string, len(groupNames))
	for i, name := range groupNames {
		switch {
		case boxes && i == g:
			tabs[i] = styles.Pane.ActiveTab.Render(name)
		case boxes:
			tabs[i] = styles.Pane.Tab.Render(name)
		case i == g:
			tabs[i] = styles.Overlay.ActiveTab.Wrap("▸" + name + " ")
		default:
			tabs[i] = styles.Overlay.Tab.Wrap(" " + name + " ")
		}
	}
	if boxes {
		return tabRow{tabs, 0, strings.Split(lipgloss.JoinHorizontal(lipgloss.Bottom, tabs...), "\n")}
	}
	return tabRow{tabs, 1, []string{strings.Join(tabs, " ")}}
}

// besideSample sets a sample of the theme called name to the right of the list in win, at most h rows high.
// That theme is already applied, to the viewer or to the config preview.
func besideSample(win []string, name string, width, h int) []string {
	left := lipgloss.NewStyle().Width(width).Render(strings.Join(win, "\n"))
	sample := append([]string{styles.Overlay.Title.Wrap(name)}, strings.Split(styles.Overlay.Sample, "\n")...)
	for i := range sample {
		sample[i] = styles.Pane.Edge.Wrap("│ ") + sample[i]
	}
	right := strings.Join(sample[:min(len(sample), h)], "\n")
	return strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, left, right), "\n")
}

// clickTargets cuts named layers out of a finished box. That keeps its painted background, and gives the
// mouse the same geometry as the renderer.
type clickTargets struct {
	lines  []string // the box
	layers []*lipgloss.Layer
}

func (t *clickTargets) add(id string, x, y, width, height int) {
	cells := make([]string, height)
	for i := range cells {
		cells[i] = ansi.Cut(t.lines[y+i], x, x+width)
	}
	t.layers = append(t.layers, lipgloss.NewLayer(strings.Join(cells, "\n")).ID(id).X(x).Y(y).Z(1))
}

func (t *clickTargets) addTabs(tabs tabRow) {
	x := 3
	for i, tab := range tabs.tabs {
		width := lipgloss.Width(tab)
		t.add("group/"+strconv.Itoa(i), x, 2, width, len(tabs.rows))
		x += width + tabs.gap
	}
}

func (m *model) panelWidth() int {
	switch {
	case m.linting:
		return min(m.w-4, 110)
	case m.jumping:
		return min(m.w-4, 80)
	default:
		return min(m.w-4, 100)
	}
}

func (m *model) detailHeight() int {
	if m.linting && m.h >= 14 {
		return min(6, max(3, m.h/6))
	}
	if (m.listing || m.chooser != nil && m.chooser.detail) && m.h >= 18 {
		return 2
	}
	return 0
}

func (m *model) panelBounds(n int) rect {
	_, _, d := m.layout()
	w := m.panelWidth()
	h := min(n, max(m.h-8-m.detailHeight(), 1)) + 6 + m.detailHeight()
	return rect{x: (m.w - w) / 2, y: max((d.y+d.h-h)/2, 0), w: w, h: h}
}

// View is the screen for Bubble Tea: the alternate screen, with mouse clicks and drags reported.
func (m *model) View() tea.View {
	v := tea.NewView(m.page.Paint(m.view(), m.w))
	if m.doc != nil {
		v.WindowTitle = "mcat · " + strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, ansi.Strip(filepath.Base(m.doc.Path)))
	}
	if m.fg != nil && m.fg.slow {
		v.ProgressBar = tea.NewProgressBar(tea.ProgressBarIndeterminate, 0)
	}
	v.AltScreen = true
	v.MouseMode = tea.MouseModeAllMotion // motion without a button too, for hover
	v.ReportFocus = true                 // FocusMsg checks the file for changes at once
	return v
}
