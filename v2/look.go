package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"mark2/internal/config"
	"mark2/internal/doc"
	"mark2/internal/keys"
	"mark2/internal/theme"
)

// mark2's look: sections set apart by spacing and one thin rule rather than boxes, focus shown by a
// marker and an accent header, the document at a readable width, overlays over a dimmed screen.
// Styles are Lip Gloss styles, built per theme in newLook; the body is assembled row by row.

const (
	sidePad = 1  // columns inside each side of a sidebar section
	minDocW = 48 // the sidebar narrows before the document gets narrower than this
	minW    = 40 // below this size there is no room for mark2: it says so instead
	minH    = 10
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

// header is a section's first row, w cells wide: its name, and the focus marker when it has focus.
func (m *model) header(name string, w int, focused bool) string {
	if focused {
		return pad(styles.Pane.Marker+styles.Pane.LabelFocus.Wrap(name), w)
	}
	return pad(" "+styles.Pane.Label.Wrap(name), w)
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
func (m *model) section(name string, l *list, r rect, focused bool) []string {
	in := r.inner()
	out := append(make([]string, 0, r.h), m.header(name, r.w, focused))
	side := strings.Repeat(" ", sidePad)
	hover := -1
	if m.ptrIn && in.has(m.ptr.Col, m.ptr.Line) {
		hover = l.at(m.ptr.Line - in.y)
	}
	for _, row := range l.view(in.h, in.w, focused, hover) {
		out = append(out, side+row+theme.Reset+side)
	}
	return out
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
	left, right := strings.Repeat(" ", da.x-d.x), strings.Repeat(" ", max(d.x+d.w-1-(da.x+da.w), 0))
	body[0] = m.header(m.crumbs(), d.w, m.focus == docPane)
	bar := scrollbar(m.top(), len(m.doc.Lines), da.h)
	for r := range da.h {
		row := m.docRow(m.top()+r, da.w)
		if m.doc.Empty && r == da.h/2 {
			row = styles.Muted.Wrap(pad(strings.Repeat(" ", max(da.w-18, 0)/2)+"This file is empty", da.w))
		}
		edge := " "
		if bar[r] {
			edge = styles.Pane.Thumb
		}
		body[r+1] = left + row + theme.Reset + right + edge
	}

	if f.w > 0 {
		side := append(m.section("files", &m.files, f, m.focus == filesPane), m.section("contents", &m.toc, t, m.focus == tocPane)...)
		fbar := scrollbar(m.files.top(), m.files.count(), f.h-1)
		tbar := scrollbar(m.toc.top(), m.toc.count(), t.h-1)
		for r := range body {
			rule := styles.Pane.Rule
			switch fr, tr := r-1, r-f.h-1; {
			case fr >= 0 && fr < len(fbar) && fbar[fr], tr >= 0 && tr < len(tbar) && tbar[tr]:
				rule = styles.Pane.Thumb
			}
			body[r] = side[r] + rule + body[r]
		}
	}

	if m.flash != nil && m.copyPopup { // over the document's top-right corner, without dimming it
		box := strings.Split(m.boxed("copied", []string{m.flashNote}, ansi.StringWidth(m.flashNote)+6), "\n")
		x := max(da.x+da.w-ansi.StringWidth(box[0]), 0)
		for i, l := range box {
			if r := i + 1; r < len(body) {
				body[r] = splice(body[r], x, l)
			}
		}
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
	}
	out := strings.Join(body, "\n") + "\n" + m.status()
	if m.footH() == 2 {
		out += "\n" + m.hints[m.context()]
	}
	return out
}

// tooSmall fills the screen with a note on the size mark2 needs.
func (m *model) tooSmall() string {
	msg := []string{
		styles.Accent.Wrap("mark2 needs a bigger terminal"),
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
func (m *model) overlay(body []string, box string) { overlayOn(body, box, m.w) }

// overlayOn centres box over body, w cells wide, and dims what is around it.
func overlayOn(body []string, box string, w int) {
	lines := strings.Split(box, "\n")
	bw := lipgloss.Width(box)
	x, y := max((w-bw)/2, 0), max((len(body)-len(lines))/2, 0)
	for r := range body {
		dim := styles.Overlay.Scrim + ansi.Strip(body[r]) + theme.Reset
		if i := r - y; i >= 0 && i < len(lines) {
			dim = ansi.Truncate(dim, x, "") + theme.Reset + lines[i] + theme.Reset + styles.Overlay.Scrim + ansi.TruncateLeft(ansi.Strip(body[r]), x+bw, "") + theme.Reset
		}
		body[r] = dim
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
	return strings.Join(out, "\n")
}

// status is the status bar: the mode, then the heading being read or a message, then matches and how
// far through the document the view is. The file's path is the document's header.
func (m *model) status() string {
	c, bar := m.context(), styles.Status
	mode := bar.Mode.Wrap(" " + contextNames[c] + " ")
	right := ""
	switch {
	case len(m.matches) > 0:
		right = bar.Bar.Wrap(fmt.Sprintf("%d/%d", m.match+1, len(m.matches))) + bar.Dim.Wrap(" matches · ")
	case m.find.Value() != "":
		right = styles.Error.Wrap("no matches") + bar.Dim.Wrap(" · ")
	}
	if c == ctxFind {
		fill := max(m.w-lipgloss.Width(mode)-lipgloss.Width(right), 0)
		return mode + pad(m.find.View(), fill) + right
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

	n := len(m.doc.Lines)
	pct := 100
	if n > m.viewH() {
		pct = m.top() * 100 / (n - m.viewH())
	}
	const meterW = 7
	done := pct * meterW / 100
	right += bar.Dim.Wrap(fmt.Sprintf("%d%% ", pct)) +
		bar.MeterOn.Wrap(strings.Repeat("▰", done)) + bar.MeterOff.Wrap(strings.Repeat("▱", meterW-done)) + bar.Bar.Wrap(" ")
	fill := max(m.w-lipgloss.Width(mode)-lipgloss.Width(right), 0)
	return mode + bar.Bar.Wrap(pad(left, fill)) + right
}

// helpW and helpH are the room the ? screen has inside its box: border, padding and a margin.
func (m *model) helpW() int { return max(m.w-10, 20) }
func (m *model) helpH() int { return max(m.h-8, 1) }

// helpBox shows the keys by section, scrolled to helpTop when they don't all fit.
func (m *model) helpBox() string {
	w := 0
	for _, l := range m.fullHelp {
		w = max(w, ansi.StringWidth(l))
	}
	end := min(m.helpTop+m.helpH(), len(m.fullHelp))
	title := m.helpTitle()
	if len(m.fullHelp) > m.helpH() {
		title += fmt.Sprintf(" · %d–%d of %d, ↑↓ scroll", m.helpTop+1, end, len(m.fullHelp))
	}
	return m.boxed(title, m.fullHelp[m.helpTop:end], min(max(w, lipgloss.Width(title)+4)+6, m.w))
}

// window is the part of rows, at most h long, that keeps cur in view, and where it starts.
func window[T any](rows []T, cur, h int) ([]T, int) {
	h = max(min(h, len(rows)), 0)
	top := max(min(cur-h/2, len(rows)-h), 0)
	return rows[top : top+h], top
}

// tableBox shows rows as a table with a header, the cursor row highlighted, scrolled to keep it in view.
// Column widths come from all the rows, not just those on screen, so columns stay put while scrolling;
// the last column takes the room that is left.
func (m *model) tableBox(title string, headers []string, rows [][]string, cur, w int) string {
	inner := w - 6
	widths := make([]int, len(headers)) // content widths: the table pads each column by two cells
	last := len(widths) - 1
	for c := range last {
		widths[c] = ansi.StringWidth(headers[c])
		for _, r := range rows {
			widths[c] = max(widths[c], ansi.StringWidth(r[c]))
		}
	}
	widths[last] = inner - 2
	for c := range last {
		widths[last] -= widths[c] + 2
	}
	widths[last] = max(widths[last], 1)

	win, top := window(rows, cur, max(m.h-8, 3)) // the box adds 6 rows: border, padding, header and its rule
	lines := tableLines(headers, widths, win, cur-top)
	if r := m.overlayRow(len(rows), cur, m.ptr.Line); m.ptrIn && r >= 0 && r != cur { // the row under the pointer
		lines[2+r-top] = styles.List.CursorBlur.Wrap(ansi.Strip(lines[2+r-top]))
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
		rows[i] = []string{ansi.Truncate(text, 34, "…"), l.Target, kind}
	}
	return m.tableBox("Links · "+filepath.Base(m.doc.Path), []string{"Text", "Target", ""}, rows, m.linkCur, min(m.w-4, 100))
}

// jumpBox lists the headings that match the filter, indented by level, with their source lines.
func (m *model) jumpBox() string {
	rows := make([][]string, len(m.jumpHits))
	for i, j := range m.jumpHits {
		h := m.doc.Headings[j]
		rows[i] = []string{fmt.Sprint(h.Src), strings.Repeat("  ", h.Level-1) + h.Title}
	}
	return m.tableBox("Headings · "+filepath.Base(m.doc.Path), []string{"Line", "Heading"}, rows, m.jumpCur, min(m.w-4, 80))
}

// lintBox lists the lint issues of the open file.
func (m *model) lintBox() string {
	rows := make([][]string, len(m.issues))
	for i, is := range m.issues {
		rows[i] = []string{fmt.Sprint(is.Line), is.Rule, is.Text}
	}
	return m.tableBox("Lint · "+filepath.Base(m.doc.Path), []string{"Line", "Rule", "Finding"}, rows, m.lintCur, min(m.w-4, 110))
}

// orphanBox asks whether to remove the themes the config names or keeps that can't be shown.
func (m *model) orphanBox() string {
	lines := []string{styles.Text.Wrap("Your config names themes that don't exist, or copy one that doesn't:"), ""}
	for _, o := range m.orphans {
		lines = append(lines, styles.Warning.Wrap("• ")+styles.Muted.Wrap(o.String()))
	}
	lines = append(lines, "", styles.Accent.Wrap("y")+styles.Muted.Wrap(" remove them for good   ")+styles.Accent.Wrap("n")+styles.Muted.Wrap(" keep them (asked again next time)"))
	return m.boxed("Missing themes", lines, min(84, m.w))
}

var groupNames = [3]string{"Dark", "Light", "Custom"}

// pickerBox shows the picker's group tabs over the themes of the current group, each with its colours.
// The theme under the cursor is already applied. The box keeps one height as groups change.
func (m *model) pickerBox() string {
	return m.themeBox(m.groups, m.swatches, m.pickGroup, m.pickCur, "Theme", min(56, m.w), max(m.h-12, 3))
}

// themeBox draws theme groups as tabs over the themes of group g, cursor on cur, at most h rows of themes.
// The theme picker and the config editor's theme popup share it.
func (m *model) themeBox(groups [3][]string, swatches map[string]string, g, cur int, title string, w, h int) string {
	const nameW = 24
	tabs := make([]string, len(groupNames))
	for i, name := range groupNames {
		tabs[i] = styles.Overlay.Tab.Wrap(" " + name + " ")
		if i == g {
			tabs[i] = styles.Overlay.Title.Wrap("▸" + name + " ")
		}
	}
	list := groups[g]
	rows := make([]string, len(list))
	for i, name := range list {
		label := styles.Muted.Wrap("  " + pad(name, nameW))
		if i == cur {
			label = styles.Accent.Wrap("› " + pad(name, nameW))
		}
		rows[i] = label + swatches[name]
	}
	if len(list) == 0 {
		rows = []string{styles.Muted.Wrap("No custom themes yet. Add a file to"), styles.Muted.Wrap(config.TildePath(config.ThemesDir([]string{config.Path()})) + " with from:")}
	}
	most := 0
	for _, l := range groups {
		most = max(most, len(l))
	}
	h = min(most, h)
	win, _ := window(rows, cur, h)
	for len(win) < h {
		win = append(win, "")
	}
	title = fmt.Sprintf("%s · %s %d/%d", title, strings.ToLower(groupNames[g]), min(cur+1, len(list)), len(list))
	return m.boxed(title, append([]string{strings.Join(tabs, ""), ""}, win...), w)
}
