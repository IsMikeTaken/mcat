package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/colorprofile"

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
	cmds := m.cmds
	m.cmds = nil
	return m, tea.Batch(append(cmds, cmd)...)
}

// update handles one message. Each case is one line or one call: what a message means is in its method.
func (m *model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case renderMsg:
		if msg.gen == m.gen && m.doc != nil {
			m.reload()
		}
	case tea.BackgroundColorMsg:
		m.terminalBG, m.bgKnown, m.bgDark = msg.Color, true, msg.IsDark()
		m.restyle()
		m.buildHints()
	case tea.ColorProfileMsg:
		m.setProfile(msg.Profile)
	case loadedMsg:
		m.loaded(msg)
	case filesMsg:
		m.filesListed(msg)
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
		m.findDone(msg)
	case lintFinished:
		if msg.job == m.lintJob {
			m.lintJob, m.lintReady = nil, &msg
		}
	case watchMsg:
		m.checkDisk()
		m.cmds = append(m.cmds, watch())
	case tea.FocusMsg: // back from the editor or another window: don't wait for the tick
		m.setBlurred(false)
		m.checkDisk()
	case tea.BlurMsg:
		m.setBlurred(true)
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
		m.resize(msg.Width, msg.Height)
	case ConfigReloadedMsg:
		m.configReloaded(msg)
	case ConfigSavedMsg:
		return m.configSaved(msg)
	case BrowserOpenedMsg:
		m.msg = "opened " + msg.url
		if msg.err != nil {
			m.msg = styles.Error.Wrap("✗ browser: " + msg.err.Error())
		}
	case FileModifiedMsg:
		m.fileModified(msg)
	case tea.PasteMsg:
		if m.picking && m.themeFilter.typing {
			m.themeFilter.update(msg, m.groups[m.pickGroup])
			m.pickCur = 0
			m.previewPick()
			return nil
		}
		return m.typed(msg)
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
		return m.spinOn(msg)
	case msgExpireMsg:
		if msg.gen == m.msgGen && !m.sticky() {
			m.msg = ""
		}
	default:
		return m.typed(msg)
	}
	return nil
}

// typed passes a paste, or a message of the input's own such as its cursor blinking, to the open input.
func (m *model) typed(msg tea.Msg) tea.Cmd {
	switch {
	case m.asking != nil:
		return m.askKey(msg)
	case m.chooser != nil:
		return m.chooserKey(msg)
	case m.finding || m.jumping || m.outline != nil:
		return m.updateFilter(msg)
	}
	return nil
}

// setProfile adapts to the terminal's colours, once Bubble Tea has found them out.
func (m *model) setProfile(p colorprofile.Profile) {
	if p == m.prof {
		return
	}
	m.prof = p
	m.restyle()
	m.refreshTree()
	m.buildHints()
	m.stale = m.doc != nil // code and markdown surfaces depend on it
}

func (m *model) setBlurred(b bool) {
	m.blurred = b
	m.restyle()
}

// spinOn turns the spinner while a render is waited for. It stops until the next one.
func (m *model) spinOn(msg spinner.TickMsg) tea.Cmd {
	if m.fg == nil {
		m.spinning = false
		return nil
	}
	var cmd tea.Cmd
	m.spin, cmd = m.spin.Update(msg)
	return cmd
}

// filesListed takes a folder's files: for the quick open, or to browse the folder.
func (m *model) filesListed(msg filesMsg) {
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
}

// resize fits everything to a new terminal size. The first one opens the first file.
func (m *model) resize(w, h int) {
	oldW := m.docArea().w
	m.w, m.h = w, h
	m.find.SetWidth(max(1, m.w-24))
	if m.asking != nil {
		m.asking.input.SetWidth(max(1, m.w-24))
	}
	m.jumpIn.SetWidth(max(1, m.w-12))
	m.buildHints()
	if m.pending != "" {
		m.openFirst()
	} else if m.doc != nil && m.docArea().w != oldW {
		m.stale = true // until then the old lines are cut to the new width
	}
	if f, t, _ := m.layout(); m.focus == filesPane && f.w == 0 || m.focus == tocPane && t.w == 0 {
		m.closeOutline(false)
		m.focus = docPane // the sidebar went away
	}
}

// openFirst opens the file mcat was started on, where the reader was last time.
func (m *model) openFirst() {
	h := how{}
	if r := m.resume; r != nil {
		h.then = func() { m.scrollTo(r.Line(m.doc)) }
		m.resume = nil
	}
	m.open(m.pending, h)
	m.pending = ""
}

func (m *model) configReloaded(msg ConfigReloadedMsg) {
	m.apply(msg.settings)
	m.msg = styles.Success.Wrap("✓ ") + "config reloaded"
	if len(msg.warnings) > 0 {
		m.msg = styles.Warning.Wrap("! config: " + strings.Join(msg.warnings, "; "))
	}
}

func (m *model) configSaved(msg ConfigSavedMsg) tea.Cmd {
	if msg.err != nil {
		m.msg = styles.Error.Wrap("✗ couldn't save " + msg.what + ": " + msg.err.Error())
		return nil
	}
	m.msg = styles.Success.Wrap("✓ ") + msg.what + " saved to " + config.TildePath(msg.path)
	if msg.forget == "" {
		return nil
	}
	delete(m.views, msg.forget) // the config now says it: read it from there
	delete(m.widths, msg.forget)
	m.ruleW, m.stale = -1, true
	return reloadConfig
}

// fileModified shows a file again after the editor closed.
func (m *model) fileModified(msg FileModifiedMsg) {
	switch {
	case msg.err != nil:
		m.msg = styles.Error.Wrap("✗ editor: " + msg.err.Error())
	case m.doc != nil && m.doc.Path == msg.path:
		m.open(msg.path, how{keep: true, then: func() { m.msg = "reloaded " + filepath.Base(msg.path) }})
	}
}
