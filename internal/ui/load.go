package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/doc"
)

// Files are rendered off the UI loop. A cache hit shows at once; otherwise a job renders the file in the
// background and the model shows it when its loadedMsg arrives, unless a newer request replaced it.

const (
	// docCacheSize is how many rendered files are kept, so going back, revisiting a file or returning to a
	// theme shows it at once. A large file can keep tens of MB (see docs/performance.md).
	docCacheSize  = 8
	docCacheBytes = 32 << 20
	// slowDelay is how long a render runs before the status line says so.
	slowDelay = 100 * time.Millisecond
	// prefetchDelay is how long the cursor rests on a file or link before it is rendered into the cache.
	prefetchDelay = 250 * time.Millisecond
)

// renderSlots bounds the renders running at once. glamour can't be stopped mid-render, so a cancelled job
// keeps its slot until that stage ends; the bound stops rapid navigation from piling renders up.
var renderSlots = make(chan struct{}, 2)

// errBusy is a prefetch that found no free slot. Prefetches never wait: they only use idle time.
var errBusy = errors.New("render slots busy")

// docKey is everything a rendered file depends on. Editing the file on disk changes mod or size.
type docKey struct {
	path      string
	mod, size int64
	width     int
	theme     string
	cfg       int  // config generation: a reload may redefine a custom theme under the same name
	full      bool // R was pressed: rendered despite the limit
	limit     int64
	basic     bool // drawn for 16 colours, without surfaces
	view      doc.View
}

// how says what to do when an opened file shows.
type how struct {
	fromTree bool   // keep the tree cursor where the user moved it while rendering
	remember bool   // push the file being left onto the back history
	keep     bool   // the same file again (theme, width, edit): keep the scroll position
	then     func() // anything else, such as scrolling to an anchor
}

// job is one background render. A prefetch has no how: it only fills the cache.
type job struct {
	id     int
	key    docKey
	how    *how
	cancel context.CancelFunc
	run    tea.Cmd // the render itself; Bubble Tea runs it on its own goroutine
	slow   bool    // running past slowDelay
	start  time.Time
}

type loadedMsg struct {
	id  int
	key docKey
	doc *doc.Doc
	err error
}

type slowMsg struct{ id int }

type prefetchMsg struct{ gen int }

// watchDelay is how often the open file is checked for changes on disk.
const watchDelay = time.Second

// watchMsg is the live-reload tick. Only Init and its own handler start one, so there is a single chain.
type watchMsg struct{}

func watch() tea.Cmd { return tick(watchDelay, func(time.Time) tea.Msg { return watchMsg{} }) }

// keyFor is the cache key for path as the model would render it now. Renders of an older version of the
// file are dropped.
func (m *model) keyFor(path string) (docKey, error) {
	info, err := os.Stat(path)
	if err != nil {
		return docKey{}, err
	}
	k := docKey{path, info.ModTime().UnixNano(), info.Size(), m.areaFor(m.ruleWidth(path)).w - 1, m.themeName, m.cfg, m.full[path], doc.RenderLimit, m.basic(), m.viewOf(path)}
	m.cache.RemoveIf(func(c docKey) bool { return c.path == path && (c.mod != k.mod || c.size != k.size) })
	return k, nil
}

func (m *model) cached(k docKey) bool { _, ok := m.cache.Get(k); return ok }

// newJob prepares a render of k. The options are copied now, on the UI loop.
func (m *model) newJob(k docKey, h *how) *job {
	ctx, cancel := context.WithCancel(context.Background())
	m.jobs++
	j := &job{id: m.jobs, key: k, how: h, cancel: cancel, start: time.Now()}
	o := doc.Opts{Width: k.width, Full: k.full, Limit: k.limit, Styles: styles, View: k.view}
	prefetch := h == nil
	j.run = func() tea.Msg {
		defer cancel()
		if prefetch {
			select {
			case renderSlots <- struct{}{}:
			default:
				return loadedMsg{j.id, k, nil, errBusy}
			}
		} else {
			select {
			case renderSlots <- struct{}{}:
			case <-ctx.Done():
				return loadedMsg{j.id, k, nil, ctx.Err()}
			}
		}
		defer func() { <-renderSlots }()
		d, err := doc.Load(ctx, k.path, o)
		return loadedMsg{j.id, k, d, err}
	}
	return j
}

// open shows path: from the cache at once, otherwise rendered in the background and shown when ready.
// A newer open replaces this one; until then the current file stays on screen.
func (m *model) open(path string, h how) {
	m.gen++ // a pending deferred render is replaced by this request
	if m.fg != nil {
		m.fg.cancel()
		m.fg = nil
	}
	k, err := m.keyFor(path)
	if err != nil {
		m.msg = err.Error()
		return
	}
	if d, ok := m.cache.Get(k); ok {
		m.show(d, k, h)
		return
	}
	if p := m.pf; p != nil && p.key == k { // already being prefetched: wait for that render instead
		m.pf, m.fg, p.how = nil, p, &h
	} else {
		if m.pf != nil {
			m.pf.cancel()
			m.pf = nil
		}
		m.fg = m.newJob(k, &h)
		m.cmds = append(m.cmds, m.fg.run)
	}
	id := m.fg.id
	m.cmds = append(m.cmds, tick(slowDelay, func(time.Time) tea.Msg { return slowMsg{id} }))
}

// checkDisk reloads the open file, keeping the place, if it changed on disk since it was shown. A deleted
// file stays on screen.
func (m *model) checkDisk() {
	if m.doc == nil || m.fg != nil { // nothing open, or a render is already on its way
		return
	}
	name := filepath.Base(m.shown.path)
	info, err := os.Stat(m.shown.path)
	switch {
	case err != nil:
		if m.shown.mod != -1 {
			m.shown.mod = -1 // reported once; the file written back differs from this and reloads
			m.msg = styles.Warning.Wrap("! " + name + " is gone from disk")
		}
	case info.ModTime().UnixNano() != m.shown.mod || info.Size() != m.shown.size:
		// a log being read at its end stays at its end as it grows
		follow := (m.doc.Format == doc.FormatLog || m.doc.Format == doc.FormatJSONL) && m.top() >= len(m.doc.Lines)-m.viewH()
		m.open(m.shown.path, how{keep: true, then: func() {
			m.msg = "reloaded " + name
			if follow {
				m.scrollTo(len(m.doc.Lines))
			}
		}})
	}
}

// loaded takes a finished render: into the cache, and onto the screen if it is still the one wanted.
func (m *model) loaded(msg loadedMsg) {
	if msg.err == nil {
		m.cache.Put(msg.key, msg.doc) // even a replaced render is worth keeping: back may want it
	}
	switch {
	case m.fg != nil && msg.id == m.fg.id:
		j := m.fg
		m.fg = nil
		switch {
		case errors.Is(msg.err, errBusy): // a prefetch taken over by open found no slot: render it now
			m.fg = m.newJob(j.key, j.how)
			m.cmds = append(m.cmds, m.fg.run)
		case msg.err != nil:
			m.msg = msg.err.Error()
			if j.key.path == m.shown.path { // a failed reload is tried again only when the file changes again
				m.shown.mod, m.shown.size = j.key.mod, j.key.size
			}
		default:
			m.show(msg.doc, msg.key, *j.how)
		}
	case m.pf != nil && msg.id == m.pf.id:
		m.pf = nil
	}
}

// hovered is the file the user points at without having opened it: the link under the cursor in the link
// list, the picked link, or the file under the files-pane cursor. "" for none.
func (m *model) hovered() string {
	if m.doc == nil || m.showHelp || m.picking || m.linting || m.finding {
		return ""
	}
	var target string
	switch {
	case m.listing && m.linkCur >= 0 && m.linkCur < len(m.doc.Links):
		target = m.doc.Links[m.linkCur].Target
	case m.focus == docPane && m.link >= 0 && m.link < len(m.doc.Links):
		target = m.doc.Links[m.link].Target
	case m.focus == filesPane && m.tree != nil && m.files.cur() < len(m.rows) && !m.rows[m.files.cur()].dir:
		return m.notOpen(filepath.Join(m.root, filepath.FromSlash(m.rows[m.files.cur()].path)))
	default:
		return ""
	}
	if doc.IsExternal(target) {
		return ""
	}
	file, _ := doc.Resolve(m.doc.Path, target)
	return m.notOpen(file)
}

func (m *model) notOpen(path string) string {
	if path == "" || !doc.Supported(path) || path == m.doc.Path {
		return ""
	}
	return path
}

// watchHover schedules a prefetch of the hovered file once the cursor has rested on it for prefetchDelay.
func (m *model) watchHover() {
	if h := m.hovered(); h != m.hover {
		m.hover = h
		m.pgen++
		if h != "" {
			gen := m.pgen
			m.cmds = append(m.cmds, tick(prefetchDelay, func(time.Time) tea.Msg { return prefetchMsg{gen} }))
		}
	}
}

// prefetch renders the hovered file into the cache, if the cursor is still on it and nothing else is rendering.
func (m *model) prefetch(msg prefetchMsg) {
	if msg.gen != m.pgen || m.hover == "" || m.fg != nil {
		return
	}
	k, err := m.keyFor(m.hover)
	if err != nil || m.cached(k) || (m.pf != nil && m.pf.key == k) {
		return
	}
	if m.pf != nil {
		m.pf.cancel()
	}
	m.pf = m.newJob(k, nil)
	m.cmds = append(m.cmds, m.pf.run)
}
