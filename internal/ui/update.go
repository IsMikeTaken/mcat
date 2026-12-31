package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/config"
)

// renderDelay is how long the document waits after the last theme step or resize before it is rendered
// again, so holding a key or dragging a window edge costs one render, not one per event.
const renderDelay = 150 * time.Millisecond

// renderMsg asks for the deferred render. Only the newest one (gen == model.gen) renders; older ones are dropped.
type renderMsg struct{ gen int }

func rerender(gen int) tea.Cmd {
	return tick(renderDelay, func(time.Time) tea.Msg { return renderMsg{gen} })
}

// tick starts a timer; tests swap it out so they never wait on the clock.
var tick = tea.Tick

// msgDelay is how long a status message stays; errors and warnings stay until the next key.
const msgDelay = 4 * time.Second

// msgExpireMsg clears the status message it was started for.
type msgExpireMsg struct{ gen int }

// sticky says the message is an error or a warning, which waits for the reader.
func (m *model) sticky() bool {
	return strings.HasPrefix(m.msg, styles.Error.On) || strings.HasPrefix(m.msg, styles.Warning.On)
}

// fade starts the timer that clears a new message, unless it is sticky.
func (m *model) fade() tea.Cmd {
	m.msgGen++
	if m.msg == "" || m.sticky() {
		return nil
	}
	gen := m.msgGen
	return tick(msgDelay, func(time.Time) tea.Msg { return msgExpireMsg{gen} })
}

// loading is the note for the render the user waits for: the spinner, the file and how long it has taken.
func (m *model) loading() string {
	return styles.Accent.Wrap(m.spin.View()) + " rendering " + filepath.Base(m.fg.key.path) +
		fmt.Sprintf(" · %.1f s", time.Since(m.fg.start).Seconds())
}

// Update handles a message, then starts the deferred render if the document went stale. A new request
// supersedes the pending one, so a burst of theme steps or resizes ends in a single render.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	before := m.msg
	cmd := m.update(msg)
	if m.lintReady != nil && m.context() <= ctxDoc && len(m.orphans) == 0 {
		result := m.lintReady
		m.lintReady = nil
		m.showLint(result.issues, result.err)
	}
	if m.msg != before {
		m.cmds = append(m.cmds, m.fade())
	}
	if m.fg != nil && !m.spinning {
		m.spinning = true
		m.cmds = append(m.cmds, m.spin.Tick)
	}
	if m.stale && m.fg == nil {
		m.stale = false
		if k, err := m.keyFor(m.doc.Path); err == nil && m.cached(k) {
			m.reload() // rendered before for this theme and width: no need to wait
		} else {
			m.gen++
			m.cmds = append(m.cmds, rerender(m.gen))
		}
	}
	m.sizeLists()
	m.watchHover()
	m.markHeading()
	cmds := append(m.cmds, cmd)
	m.cmds = nil
	return m, tea.Batch(cmds...)
}

func (m *model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case renderMsg:
		if msg.gen == m.gen && m.doc != nil {
			m.reload()
		}
	case tea.BackgroundColorMsg:
		m.terminalBG = msg.Color
		m.bgKnown, m.bgDark = true, msg.IsDark()
		m.restyle()
		m.buildHints()
	case tea.ColorProfileMsg:
		if msg.Profile != m.prof {
			m.prof = msg.Profile
			m.restyle()
			m.refreshTree()
			m.buildHints()
			m.stale = m.doc != nil // code and markdown surfaces depend on it
		}
	case loadedMsg:
		m.loaded(msg)
	case filesMsg:
		switch {
		case !msg.browse:
			if m.chooser != nil && m.quick != nil {
				m.quick(msg.root, msg.files)
			}
		case len(msg.files) == 0:
			m.msg = "no supported files in " + msg.root
		default:
			m.lastSearch = nil
			m.setFolder(msg.root, msg.files)
			m.focus = docPane
			if m.multi() {
				m.focus = filesPane
			}
			m.openAt(filepath.Join(msg.root, msg.files[0]), nil)
		}
	case listMsg:
		if c := m.chooser; c != nil && c.input != nil && c.input.Value() == msg.typed {
			m.setRows(c, msg.rows, "no such path")
		}
	case grepMsg:
		if m.found != nil {
			m.found(msg)
		}
	case marksMsg:
		m.showMarks(msg)
	case findFinished:
		if msg.job == m.findJob {
			m.findJob = nil
			m.matches, m.codeFind = msg.matches, msg.code
			if n := m.matches.Count(); n != 0 {
				m.match = m.matches.FirstAtOrAfter(m.top()) % n
				m.showMatch()
			}
		}
	case lintFinished:
		if msg.job == m.lintJob {
			m.lintJob = nil
			m.lintReady = &msg
		}
	case watchMsg:
		m.checkDisk()
		m.cmds = append(m.cmds, watch())
	case tea.FocusMsg: // back from the editor or another window: don't wait for the tick
		m.blurred = false
		m.restyle()
		m.checkDisk()
	case tea.BlurMsg:
		m.blurred = true
		m.restyle()
	case flashMsg:
		if msg.gen == m.flashGen {
			m.flash = nil
		}
	case slowMsg:
		if m.fg != nil && m.fg.id == msg.id {
			m.fg.slow = true
		}
	case prefetchMsg:
		m.prefetch(msg)
	case tea.WindowSizeMsg:
		oldW := m.docArea().w
		m.w, m.h = msg.Width, msg.Height
		m.find.SetWidth(max(1, m.w-24))
		if m.asking != nil {
			m.asking.input.SetWidth(max(1, m.w-24))
		}
		m.jumpIn.SetWidth(max(1, m.w-12))
		m.buildHints()
		if m.pending != "" {
			h := how{}
			if r := m.resume; r != nil { // back where the reader was last time
				h.then = func() { m.scrollTo(r.Line(m.doc)) }
				m.resume = nil
			}
			m.open(m.pending, h)
			m.pending = ""
		} else if m.doc != nil && m.docArea().w != oldW {
			m.stale = true // until then the old lines are cut to the new width
		}
		if f, t, _ := m.layout(); (m.focus == filesPane && f.w == 0) || (m.focus == tocPane && t.w == 0) {
			m.closeOutline(false)
			m.focus = docPane // the sidebar went away
		}
	case ConfigReloadedMsg:
		m.apply(msg.settings)
		m.msg = styles.Success.Wrap("✓ ") + "config reloaded"
		if len(msg.warnings) > 0 {
			m.msg = styles.Warning.Wrap("! config: " + strings.Join(msg.warnings, "; "))
		}
	case ConfigSavedMsg:
		m.msg = styles.Success.Wrap("✓ ") + msg.what + " saved to " + config.TildePath(msg.path)
		if msg.err != nil {
			m.msg = styles.Error.Wrap("✗ couldn't save " + msg.what + ": " + msg.err.Error())
		} else if msg.forget != "" { // the config now says it: read it from there
			delete(m.views, msg.forget)
			delete(m.widths, msg.forget)
			m.ruleW, m.stale = -1, true
			return reloadConfig
		}
	case BrowserOpenedMsg:
		m.msg = "opened " + msg.url
		if msg.err != nil {
			m.msg = styles.Error.Wrap("✗ browser: " + msg.err.Error())
		}
	case FileModifiedMsg:
		switch {
		case msg.err != nil:
			m.msg = styles.Error.Wrap("✗ editor: " + msg.err.Error())
		case m.doc != nil && m.doc.Path == msg.path:
			m.open(msg.path, how{keep: true, then: func() { m.msg = "reloaded " + filepath.Base(msg.path) }})
		}
	case tea.PasteMsg:
		if m.picking && m.themeFilter.typing {
			m.themeFilter.update(msg, m.groups[m.pickGroup])
			m.pickCur = 0
			m.previewPick()
		} else if m.asking != nil {
			return m.askKey(msg)
		} else if m.chooser != nil {
			return m.chooserKey(msg)
		} else if m.finding || m.jumping || m.outline != nil {
			return m.updateFilter(msg)
		}
	case tea.MouseMsg:
		m.mouse(msg)
		if m.focus != docPane {
			m.tab = m.focus
		}
	case tea.KeyPressMsg:
		m.flash = nil
		if m.sticky() { // an error or warning stays until the reader does something
			m.msg = ""
		}
		return m.key(msg)
	case spinner.TickMsg:
		if m.fg == nil { // nothing to wait for: the spinner stops until the next render
			m.spinning = false
			return nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return cmd
	case msgExpireMsg:
		if msg.gen == m.msgGen && !m.sticky() {
			m.msg = ""
		}
	default:
		if m.asking != nil {
			return m.askKey(msg)
		}
		if m.chooser != nil {
			return m.chooserKey(msg)
		}
		if m.finding || m.jumping || m.outline != nil {
			return m.updateFilter(msg)
		}
	}
	return nil
}
