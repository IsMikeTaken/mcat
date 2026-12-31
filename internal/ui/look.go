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
		if m.msg != "" {
			return pad(" "+m.msg, m.w)
		}
		if m.fg != nil {
			return pad(" "+m.loading(), m.w)
		}
		return pad(" rendering…", m.w)
	}
	if m.w < minW || m.h < minH {
		return m.tooSmall()
	}
	f, t, d := m.layout()
	da := m.docArea()

	body := make([]string, d.h)
	// the document: its path, then its lines at the reading width, with the scrollbar on the right
	frame := m.paneFrame(docPane)
	rail := frame.edge.Wrap("│")
	left := rail + strings.Repeat(" ", da.x-d.x-1)
	right := strings.Repeat(" ", max(d.x+d.w-1-(da.x+da.w), 0))
	title := m.crumbs()
	if len(m.doc.Lines) > da.h {
		title += styles.Muted.Wrap(fmt.Sprintf(" · %d%%", m.readPercent()))
	}
	body[0] = frame.top(title, d.w)
	bar := scrollbar(m.top(), len(m.doc.Lines), da.h)
	for r := 1; r < d.h; r++ {
		body[r] = rail + strings.Repeat(" ", d.w-2) + rail
	}
	top := m.top()
	headings, blocks := m.doc.Headings, m.doc.Blocks
	head := sort.Search(len(headings), func(i int) bool { return headings[i].Line >= top })
	block := sort.Search(len(blocks), func(i int) bool { return blocks[i].To > top })
	for r := range da.h {
		line := m.lineAt(r)
		margin := left
		mark := ""
		if head < len(headings) && headings[head].Line == line {
			mark = "#"
			head++
		}
		for block < len(blocks) && blocks[block].To <= line {
			block++
		}
		if block < len(blocks) && !m.doc.Filterable() { // shown line by line, the lines carry their own numbers
			b := blocks[block]
			if line > b.From && !strings.HasPrefix(b.Lang, "mermaid") {
				mark = strconv.Itoa(line - b.From)
			}
		}
		if mark != "" && len(mark)+1 <= da.x-d.x-1 {
			margin = rail + strings.Repeat(" ", da.x-d.x-2-len(mark)) + styles.Muted.Wrap(mark+" ")
		}
		row := m.docRow(line, da.w)
		if m.doc.Empty && r == da.h/2 {
			row = styles.Muted.Wrap(pad(strings.Repeat(" ", max(da.w-18, 0)/2)+"This file is empty", da.w))
		}
		edge := rail
		if bar[r] {
			edge = styles.Pane.Thumb
		}
		body[da.y-d.y+r] = margin + row + theme.Reset + right + edge
	}

	body[d.h-1] = frame.bottom(d.w)
	if f.w+t.w > 0 {
		var side []string
		if f.w > 0 {
			side = m.section("files", &m.files, f, m.focus == filesPane)
		}
		if t.w > 0 {
			side = append(side, m.section("contents", &m.toc, t, m.focus == tocPane)...)
		}
		switch {
		case m.w < minSideW: // a drawer over the document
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

	if m.flash != nil && m.copyPopup { // over the document's top-right corner, without dimming it
		box := m.boxed("copied", []string{m.flashNote}, min(m.w, ansi.StringWidth(m.flashNote)+6))
		x := max(da.x+da.w-lipgloss.Width(box), 0)
		drawLayer(body, box, x, da.y, m.w)
	}
	switch {
	case len(m.orphans) > 0:
		m.overlay(body, m.orphanBox())
	case m.showHelp:
		m.overlay(body, m.helpBox())
	case m.picking:
		m.overlay(body, m.pickerBox())
	case m.linting:
		m.overlay(body, m.lintBox())
	case m.listing:
		m.overlay(body, m.linksBox())
	case m.jumping:
		m.overlay(body, m.jumpBox())
	case m.chooser != nil:
		m.overlay(body, m.chooserBox())
	}
	out := strings.Join(body, "\n") + "\n" + m.status()
	if m.footH() == 2 {
		out += "\n" + m.hints[m.context()]
	}
	return out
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
		right = styles.Muted.Wrap(" searching… ")
	case m.matches.Count() > 0:
		right = bar.Bar.Wrap(fmt.Sprintf("%d/%d", m.match+1, m.matches.Count())) + bar.Dim.Wrap(" matches · ")
	case m.find.Value() != "":
		right = styles.Error.Wrap("no matches") + bar.Dim.Wrap(" · ")
	}
	if c == ctxFind {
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
		*p = pickerPanel{title: title, width: w, headers: headers, rows: rows}
		inner := w - 6
		widths := make([]int, len(headers)) // content widths: the table pads each column by two cells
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

		p.widths = widths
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
	lines := append([]string(nil), p.lines...)
	if r := m.overlayRow(len(rows), cur, m.ptr.Col, m.ptr.Line); m.ptrIn && r >= 0 && r != cur { // the row under the pointer
		lines[2+r-top] = styles.List.CursorBlur.Wrap(ansi.Strip(lines[2+r-top]))
	}
	if h := m.detailHeight(); h > 0 && len(rows) > 0 {
		row := rows[cur]
		width := w - 6
		text := row[len(row)-1]
		if m.linting {
			lines = append(lines, sectionHeading(styles.Accent.Wrap(fmt.Sprintf("Line %s", row[0])), width))
			text = row[1] + " · " + text
			width -= 2
			h--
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
			if m.linting {
				line = styles.Accent.Wrap("│ ") + styles.Text.Wrap(line)
			} else {
				line = styles.Muted.Wrap(line)
			}
			lines = append(lines, line)
		}
	}
	return m.boxed(fmt.Sprintf("%s %d/%d", title, min(cur+1, len(rows)), len(rows)), lines, w)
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
		rows[i] = []string{fmt.Sprint(h.Src), strings.Repeat("  ", h.Level-1) + h.Title}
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
		rows[i] = []string{fmt.Sprint(is.Line), is.Rule, is.Text}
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
	nameW := 12
	for _, group := range groups {
		for _, name := range group {
			nameW = max(nameW, lipgloss.Width(name))
		}
	}
	nameW = min(nameW, 22, w-20)
	tabs := make([]string, len(groupNames))
	for i, name := range groupNames {
		tabs[i] = styles.Overlay.Tab.Wrap(" " + name + " ")
		if i == g {
			tabs[i] = styles.Overlay.ActiveTab.Wrap("▸" + name + " ")
		}
	}
	tabRows := []string{strings.Join(tabs, " ")}
	tabGap := 1
	if h >= 8 {
		for i, name := range groupNames {
			style := styles.Pane.Tab
			if i == g {
				style = styles.Pane.ActiveTab
			}
			tabs[i] = style.Render(name)
		}
		tabGap = 0
		tabRows = strings.Split(lipgloss.JoinHorizontal(lipgloss.Bottom, tabs...), "\n")
		h -= len(tabRows) - 1
	}
	list := groups[g]
	most := 0
	for _, group := range groups {
		most = max(most, len(group))
	}
	h = max(1, min(most, h))
	var win []string
	if len(list) > 0 {
		win = filter.rows(list, swatches, nameW, h, cur)
	} else if filter.label() != "" {
		win = []string{styles.Muted.Wrap("No matching themes")}
	} else {
		win = []string{styles.Muted.Wrap("No custom themes yet. Add a file to"), styles.Muted.Wrap(config.TildePath(config.ThemesDir([]string{config.Path()})) + " with from:")}
	}
	for len(win) < h {
		win = append(win, "")
	}
	title = fmt.Sprintf("%s · %s %d/%d", title, strings.ToLower(groupNames[g]), min(cur+1, len(list)), len(list))
	if w >= 70 && len(list) > 0 && len(win) >= 3 {
		// The selected theme is already applied to both the viewer and the config preview.
		left := lipgloss.NewStyle().Width(nameW + 18).Render(strings.Join(win, "\n"))
		preview := strings.Split(styles.Overlay.Sample, "\n")
		preview = append([]string{styles.Overlay.Title.Wrap(list[cur])}, preview...)
		for i := range preview {
			preview[i] = styles.Pane.Edge.Wrap("│ ") + preview[i]
		}
		sample := strings.Join(preview[:min(len(preview), h)], "\n")
		win = strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, left, sample), "\n")
	}
	label := filter.label()
	if label == "" {
		label = styles.Muted.Wrap("/ filter themes")
	}
	content := append(append(tabRows, label), win...)
	reader := m.picking && filter == &m.themeFilter
	actions := reader && m.h >= 16
	apply, cancel := " Apply ", " Cancel "
	if actions {
		button := styles.Overlay.ActiveTab
		if len(list) == 0 {
			button = styles.Faint
		}
		content = append(content, "", button.Wrap(apply)+" "+styles.Overlay.Shortcut.Wrap(cancel))
	}
	box := m.boxed(title, content, min(w, max(48, nameW+54)))
	if !reader {
		return box
	}
	// Use the visible cells of the finished panel as named layers. This preserves
	// its painted background and gives the mouse the same geometry as the renderer.
	lines := strings.Split(box, "\n")
	layers := []*lipgloss.Layer{lipgloss.NewLayer(box)}
	target := func(id string, x, y, width, height int) {
		cells := make([]string, height)
		for i := range cells {
			cells[i] = ansi.Cut(lines[y+i], x, x+width)
		}
		layers = append(layers, lipgloss.NewLayer(strings.Join(cells, "\n")).ID(id).X(x).Y(y).Z(1))
	}
	x := 3
	for i, tab := range tabs {
		tw := lipgloss.Width(tab)
		target("group/"+strconv.Itoa(i), x, 2, tw, len(tabRows))
		x += tw + tabGap
	}
	if len(list) > 0 {
		first := filter.list.Paginator.Page * filter.list.Paginator.PerPage
		for i := 0; i < h && first+i < len(list); i++ {
			target("theme/"+list[first+i], 3, 3+len(tabRows)+i, min(nameW+18, lipgloss.Width(box)-6), 1)
		}
	}
	if actions {
		y := 1 + len(content)
		target("action/apply", 3, y, len(apply), 1)
		target("action/cancel", 4+len(apply), y, len(cancel), 1)
	}
	filter.layers = lipgloss.NewCompositor(layers...)
	return filter.layers.Render()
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
