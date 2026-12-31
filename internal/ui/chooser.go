package ui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	blist "charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/doc"
	"github.com/IsMikeTaken/mcat/internal/history"
)

// A chooser is a list over the screen, most with a line typed into the status bar: quick open, opening a
// path, searching the folder and bookmarks. It is drawn like the link and heading lists.
type chooser struct {
	title   string
	headers []string
	rows    [][]string
	cur     int
	note    string // shown when there are no rows
	detail  bool   // the chosen row's last column is shown in full below the list
	input   *textinput.Model

	typed    func() tea.Cmd         // after the input changed
	enter    func(i int) tea.Cmd    // i is -1 without rows
	complete func(i int) tea.Cmd    // tab
	edit     func(i int) tea.Cmd    // ctrl+e
	remove   func(i int) tea.Cmd    // delete, or d without an input
	cycle    func(i, d int) tea.Cmd // left and right
}

func (m *model) choose(c *chooser) tea.Cmd {
	m.chooser, m.panel = c, pickerPanel{}
	if c.input != nil {
		c.input.SetWidth(max(1, m.w-24))
		return c.input.Focus()
	}
	return nil
}

func (m *model) closeChooser() { m.chooser, m.panel = nil, pickerPanel{} }

// setRows replaces the chooser's rows, keeping the cursor on the list.
func (m *model) setRows(c *chooser, rows [][]string, note string) {
	c.rows, c.note = rows, note
	c.cur = max(min(c.cur, len(rows)-1), 0)
	if m.chooser == c {
		m.panel = pickerPanel{}
	}
}

func newInput(prompt, placeholder string) *textinput.Model {
	in := textinput.New()
	in.Prompt, in.Placeholder = prompt, placeholder
	in.SetStyles(styles.Find)
	return &in
}

// chooserKey handles a key, or a message for the input. What the list doesn't use is typed.
func (m *model) chooserKey(msg tea.Msg) tea.Cmd {
	c := m.chooser
	if k, ok := msg.(tea.KeyPressMsg); ok {
		name := k.String()
		if c.input == nil {
			name = m.listKeyName(name)
		}
		if cmd, taken := m.chooserAction(name); taken {
			return cmd
		}
	}
	if c.input == nil {
		return nil
	}
	before := c.input.Value()
	in, cmd := c.input.Update(msg)
	*c.input = in
	if before != in.Value() && c.typed != nil {
		c.cur = 0
		return tea.Batch(cmd, c.typed())
	}
	return cmd
}

// listKeyName is the chooser's key for a key pressed in a list without an input, where nothing is typed:
// there the movement keys work as everywhere, and some letters stand for other keys.
func (m *model) listKeyName(name string) string {
	n := m.keys.Nav
	switch {
	case name == "q":
		return "esc"
	case name == "d":
		return "delete"
	case name == "e":
		return "ctrl+e"
	case slices.Contains(n.Up.Keys(), name):
		return "up"
	case slices.Contains(n.Down.Keys(), name):
		return "down"
	case name != "enter" && slices.Contains(n.Open.Keys(), name):
		return "right"
	case slices.Contains(n.Collapse.Keys(), name):
		return "left"
	}
	return name
}

// chooserAction does what a key does in the list, and reports whether it does anything.
func (m *model) chooserAction(name string) (cmd tea.Cmd, taken bool) {
	c := m.chooser
	switch name {
	case "esc":
		m.closeChooser()
		if m.grep != nil {
			m.grep()
		}
		return nil, true
	case "up":
		c.move(-1)
		return nil, true
	case "down":
		c.move(1)
		return nil, true
	case "pgup":
		c.move(-m.h / 2)
		return nil, true
	case "pgdown":
		c.move(m.h / 2)
		return nil, true
	}
	if c.cur >= len(c.rows) { // no rows to act on
		if name == "enter" {
			return c.enter(-1), true
		}
		return nil, name == "tab"
	}
	switch {
	case name == "enter":
		return c.enter(c.cur), true
	case name == "tab" && c.complete != nil:
		return c.complete(c.cur), true
	case name == "tab":
		return nil, true
	case name == "left" && c.cycle != nil:
		return c.cycle(c.cur, -1), true
	case name == "right" && c.cycle != nil:
		return c.cycle(c.cur, 1), true
	case name == "ctrl+e" && c.edit != nil:
		return c.edit(c.cur), true
	case name == "delete" && c.remove != nil:
		return c.remove(c.cur), true
	}
	return nil, false
}

// move moves the cursor by d rows, within the list.
func (c *chooser) move(d int) { c.cur = max(min(c.cur+d, len(c.rows)-1), 0) }

func (m *model) chooserBox() string {
	c := m.chooser
	w := min(m.w-4, 100)
	if len(c.rows) == 0 {
		return m.boxed(c.title, []string{styles.Muted.Wrap(ansi.Truncate(c.note, w-6, "…"))}, w)
	}
	return m.tableBox(c.title, c.headers, c.rows, c.cur, w)
}

// relative is path as shown in a list: inside the folder being browsed, from there.
func (m *model) relative(path string) string {
	base := m.root
	if base == "" {
		base = filepath.Dir(m.doc.Path)
	}
	abs, err1 := filepath.Abs(path)
	root, err2 := filepath.Abs(base)
	if err1 != nil || err2 != nil {
		return path
	}
	if rel, err := filepath.Rel(root, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return rel
	}
	return path
}

// openAt shows a file, remembering the place being left.
func (m *model) openAt(path string, then func()) {
	m.fromSearch = false
	m.ahead = nil
	if m.doc != nil && m.doc.Path == path {
		m.history = append(m.history, m.here())
		if then != nil {
			then()
		}
		return
	}
	m.open(path, how{remember: true, then: then})
}

// here is the reader's place now.
func (m *model) here() history.Place {
	p := history.PlaceOf(m.doc, m.top())
	p.File = m.doc.Path
	return p
}

// filesMsg is a folder listed in the background: to choose from, or to browse.
type filesMsg struct {
	root   string
	files  []string
	browse bool
}

func (m *model) listFolder(root string, browse bool) tea.Cmd {
	opts := m.browsing
	return func() tea.Msg { return filesMsg{root, discover(root, opts), browse} }
}

func (m *model) quickOpen() tea.Cmd {
	c := &chooser{title: "Quick open", headers: []string{"File"}, input: newInput("file: ", "part of a name"), note: "listing…"}
	root, files := m.root, m.paths
	m.quick = func(dir string, found []string) {
		root, files = dir, found
		c.typed()
	}
	c.typed = func() tea.Cmd {
		var rows [][]string
		if q := c.input.Value(); q != "" {
			for _, r := range blist.DefaultFilter(q, files) {
				rows = append(rows, []string{files[r.Index]})
			}
		} else {
			for _, f := range files {
				rows = append(rows, []string{f})
			}
		}
		m.setRows(c, rows, "no file matches")
		return nil
	}
	c.enter = func(i int) tea.Cmd {
		if i >= 0 {
			m.closeChooser()
			m.openAt(filepath.Join(root, c.rows[i][0]), nil)
		}
		return nil
	}
	focus := m.choose(c)
	if root != "" {
		c.typed()
		return focus
	}
	return tea.Batch(focus, m.listFolder(filepath.Dir(m.doc.Path), false))
}

// setFolder makes root the folder being browsed.
func (m *model) setFolder(root string, files []string) {
	m.root, m.paths, m.tree, m.treeW, m.docRel, m.rows = root, files, nil, 0, "", nil
	m.files = fileTree{}
	if len(files) > 1 {
		slash := make([]string, len(files))
		for i, f := range files {
			slash[i] = filepath.ToSlash(f)
		}
		m.tree = buildTree(slash)
		m.treeW = m.tree.width()
		m.refreshTree()
	}
}

// expand is the path typed, from base when it isn't absolute. A trailing separator is kept.
func expand(base, typed string) string {
	if typed == "~" || strings.HasPrefix(typed, "~/") || strings.HasPrefix(typed, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			typed = home + typed[1:]
		}
	}
	if !filepath.IsAbs(typed) {
		typed = base + string(filepath.Separator) + typed
	}
	return typed
}

// listMsg is the entries that complete a typed path.
type listMsg struct {
	typed string
	rows  [][]string
}

func listEntries(base, typed string) tea.Cmd {
	return func() tea.Msg {
		dir, prefix := filepath.Split(expand(base, typed))
		var rows [][]string
		if prefix == "" && typed != "" {
			rows = append(rows, []string{"./  browse this folder"})
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			name := e.Name()
			if !strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix)) || prefix == "" && strings.HasPrefix(name, ".") {
				continue
			}
			if e.IsDir() {
				name += "/"
			}
			if rows = append(rows, []string{name}); len(rows) >= 500 {
				break
			}
		}
		return listMsg{typed, rows}
	}
}

func (m *model) openPath() tea.Cmd {
	base := filepath.Dir(m.doc.Path)
	c := &chooser{title: "Open a path", headers: []string{"Name"}, input: newInput("open: ", "a path, ~ or from this file's folder"), note: "no such path"}
	c.typed = func() tea.Cmd { return listEntries(base, c.input.Value()) }
	// chosen is the typed path with its last part replaced by row i.
	chosen := func(i int) string {
		typed := c.input.Value()
		if i < 0 {
			return typed
		}
		cut := strings.LastIndexAny(typed, `/`+string(filepath.Separator))
		return typed[:cut+1] + c.rows[i][0]
	}
	complete := func(path string) tea.Cmd {
		c.input.SetValue(path)
		c.input.CursorEnd()
		c.cur = 0
		return c.typed()
	}
	c.complete = func(i int) tea.Cmd {
		if strings.HasPrefix(c.rows[i][0], "./  ") {
			return nil
		}
		return complete(chosen(i))
	}
	c.enter = func(i int) tea.Cmd {
		browse := i >= 0 && strings.HasPrefix(c.rows[i][0], "./  ")
		if browse {
			i = -1
		}
		typed := chosen(i)
		if typed == "" {
			return nil
		}
		path := filepath.Clean(expand(base, typed))
		info, err := os.Stat(path)
		switch {
		case err != nil:
			m.msg = "no such path: " + typed
		case info.IsDir() && !browse && i >= 0:
			return complete(typed)
		case info.IsDir():
			m.closeChooser()
			return m.listFolder(path, true)
		default:
			m.closeChooser()
			m.openAt(path, nil)
		}
		return nil
	}
	return tea.Batch(m.choose(c), c.typed())
}

type hit struct {
	path string
	line int
	text string
}

// grepMsg is the lines found across the folder.
type grepMsg struct {
	chooser *chooser
	query   string
	hits    []hit
}

const maxHits = 1000

func grep(ctx context.Context, root string, files []string, query string) []hit {
	var hits []hit
	q := strings.ToLower(query)
	for _, f := range files {
		path := filepath.Join(root, f)
		if format := doc.FormatOf(path); !doc.IsText(format) {
			continue
		}
		lines, err := doc.Lines(path)
		if err != nil {
			continue
		}
		for i, l := range lines {
			if ctx.Err() != nil || len(hits) >= maxHits {
				return hits
			}
			if strings.Contains(strings.ToLower(l), q) {
				hits = append(hits, hit{path, i + 1, strings.TrimSpace(l)})
			}
		}
	}
	return hits
}

// searchFolder searches the files of the folder, or shows the last search again.
func (m *model) searchFolder() tea.Cmd {
	if m.lastSearch != nil {
		return m.choose(m.lastSearch)
	}
	root, files := m.root, m.paths
	if root == "" {
		root, files = filepath.Dir(m.doc.Path), []string{filepath.Base(m.doc.Path)}
	}
	name := root
	if abs, err := filepath.Abs(root); err == nil {
		name = abs // "Search ." says nothing
	}
	c := &chooser{title: "Search " + filepath.Base(name), headers: []string{"File", "Line", "Text"}, detail: true,
		input: newInput("search: ", "text, then enter"), note: "type what to find, then enter"}
	var hits []hit
	searched := ""
	c.typed = func() tea.Cmd {
		if m.grep != nil {
			m.grep()
		}
		return nil
	}
	m.found = func(msg grepMsg) {
		if msg.chooser != c || msg.query != c.input.Value() {
			return
		}
		hits, searched = msg.hits, msg.query
		rows := make([][]string, len(hits))
		last := ""
		for i, h := range hits {
			name := ""
			if h.path != last {
				name, last = ansi.TruncateLeft(m.relative(h.path), max(ansi.StringWidth(m.relative(h.path))-30, 0), ""), h.path
			}
			rows[i] = []string{name, strconv.Itoa(h.line), h.text}
		}
		m.setRows(c, rows, "nothing found")
	}
	c.enter = func(i int) tea.Cmd {
		q := c.input.Value()
		if q == "" {
			return nil
		}
		if q != searched {
			ctx, cancel := context.WithCancel(context.Background())
			m.grep = cancel
			m.lastSearch, searched, c.cur = c, "", 0
			m.setRows(c, nil, "searching…")
			return func() tea.Msg { defer cancel(); return grepMsg{c, q, grep(ctx, root, files, q)} }
		}
		if i < 0 {
			return nil
		}
		h := hits[i]
		m.closeChooser()
		m.find.SetValue(q)
		m.openAt(h.path, func() {
			m.scrollTo(max(m.doc.RenderedLine(h.line)-2, 0))
			m.find.SetValue(q)
			m.search()
		})
		m.fromSearch = true
		return nil
	}
	c.edit = func(i int) tea.Cmd { m.closeChooser(); return edit(hits[i].path, hits[i].line) }
	return m.choose(c)
}

// marksMsg is the bookmarks after reading or changing them.
type marksMsg struct {
	marks []history.Place
	note  string // said in the status bar; "" shows the list
	err   error
}

func (m *model) editMarks(note string, change func([]history.Place) []history.Place) tea.Cmd {
	file := m.marksFile
	if file == "" {
		return nil
	}
	return func() tea.Msg {
		if change == nil {
			return marksMsg{marks: history.Bookmarks(file), note: note}
		}
		marks, err := history.EditBookmarks(file, change)
		return marksMsg{marks, note, err}
	}
}

func (m *model) addMark() tea.Cmd {
	p := m.here()
	p.File, _ = filepath.Abs(p.File)
	return m.editMarks("bookmarked "+filepath.Base(p.File), func(marks []history.Place) []history.Place {
		return history.Add(marks, p)
	})
}

func (m *model) showMarks(msg marksMsg) {
	switch {
	case msg.err != nil:
		m.msg = styles.Error.Wrap("✗ bookmarks: " + msg.err.Error())
		return
	case msg.note != "":
		m.msg = msg.note
		return
	}
	marks := msg.marks
	c := &chooser{title: "Bookmarks", headers: []string{"File", "Line", "Heading"}, note: "none yet: " + m.keys.Read.Mark.Help().Key + " adds one"}
	for _, p := range marks {
		c.rows = append(c.rows, []string{ansi.TruncateLeft(m.relative(p.File), max(ansi.StringWidth(m.relative(p.File))-40, 0), ""), strconv.Itoa(p.Top + 1), p.Heading})
	}
	if m.chooser != nil && m.chooser.title == c.title {
		c.cur = max(min(m.chooser.cur, len(c.rows)-1), 0)
	}
	c.enter = func(i int) tea.Cmd {
		if i >= 0 {
			p := marks[i]
			m.closeChooser()
			m.openAt(p.File, func() { m.scrollTo(p.Line(m.doc)) })
		}
		return nil
	}
	c.remove = func(i int) tea.Cmd {
		gone := marks[i]
		return m.editMarks("", func(all []history.Place) []history.Place {
			return slices.DeleteFunc(all, func(p history.Place) bool { return p == gone })
		})
	}
	m.choose(c)
}
