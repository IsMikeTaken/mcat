package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"mark/internal/theme"
)

// A render reads its theme from its options only, so the UI may change the global styles while it runs.
func TestRenderUsesOnlyItsOptions(t *testing.T) {
	defer func() { styles = theme.NewStyles(theme.Builtin["monochrome"]) }()
	o := renderOpts{width: 80, limit: renderLimit, st: theme.NewStyles(theme.Builtin["orchid"])}
	styles = theme.NewStyles(theme.Builtin["orchid"])
	want, err := loadDoc(context.Background(), stress, o)
	if err != nil {
		t.Fatal(err)
	}
	styles = theme.NewStyles(theme.Builtin["harbor-light"]) // what the UI might switch to mid-render
	got, _ := loadDoc(context.Background(), stress, o)
	if strings.Join(got.lines, "\n") != strings.Join(want.lines, "\n") {
		t.Error("the render changed with the global styles")
	}
}

func TestLoadDocCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if d, err := loadDoc(ctx, stress, optsNow(80, false)); !errors.Is(err, context.Canceled) || d != nil {
		t.Errorf("cancelled render: %v %v", d, err)
	}
	if out := drawAll(ctx, []codeBlock{{"go", "x := 1\n"}}, "monokai", "terminal256"); out[0] != (drawn{}) {
		t.Errorf("cancelled drawAll still drew: %+v", out[0])
	}
}

// bigCopy writes the stress file n times over into dir.
func bigCopy(t *testing.T, dir string, n int) string {
	src, err := os.ReadFile(stress)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "big.md")
	if err := os.WriteFile(p, []byte(strings.Repeat(string(src), n)), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRenderAnywayInBackground(t *testing.T) {
	defer func(l int64) { renderLimit = l }(renderLimit)
	renderLimit = 1 << 10
	dir := t.TempDir()
	big := bigCopy(t, dir, 3) // 300 KB: well over the lowered limit, a few hundred ms to render
	m := newModel("", nil, big, defaultSettings())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if !m.doc.limited {
		t.Fatal("should open as plain text")
	}

	start := time.Now()
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("R")})
	took := time.Since(start)
	if m.fg == nil || !m.doc.limited {
		t.Fatalf("R should start a background render and keep the plain text on screen")
	}
	m.Update(slowMsg{m.fg.id})
	if s := ansi.Strip(m.status()); !strings.Contains(s, "rendering big.md ·") {
		t.Errorf("status should say it's rendering: %q", s)
	}
	for _, k := range []string{"3", "j"} { // the UI keeps working meanwhile (press would finish the render)
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
	}
	if m.top() != 1 {
		t.Errorf("scrolling during the render: top %d", m.top())
	}

	start = time.Now()
	settle(m)
	render := time.Since(start)
	if m.doc.limited || !strings.Contains(m.msg, "rendered big.md") {
		t.Fatalf("the render did not land: limited=%v msg=%q", m.doc.limited, m.msg)
	}
	if took*5 > render {
		t.Errorf("R blocked the UI loop: the keypress took %v, the render %v", took, render)
	}
	t.Logf("R keypress %v, background render %v", took, render)
}

// Rapid navigation: every superseded render is cancelled, results arriving out of order are dropped,
// only the last file shows, and no render slot is left taken.
func TestStaleJobsAbort(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# A\n", "b.md": "# B\n", "c.md": "# C\n", "start.md": "# Start\n"})
	m := newModel(dir, discover(dir), filepath.Join(dir, "start.md"), defaultSettings())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})

	var jobs []*job
	for _, f := range []string{"a.md", "b.md", "c.md"} {
		m.follow(f)
		jobs = append(jobs, m.fg)
	}
	if m.fg != jobs[2] {
		t.Fatal("the last open should be the one waited for")
	}

	msgs := make([]tea.Msg, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs { // run concurrently, as the Bubble Tea runtime would
		wg.Go(func() { msgs[i] = j.run() })
	}
	wg.Wait()
	for i := range 2 {
		if err := msgs[i].(loadedMsg).err; !errors.Is(err, context.Canceled) {
			t.Errorf("job %d should have been cancelled, got %v", i, err)
		}
	}
	for _, msg := range slices.Backward(msgs) { // deliver newest first
		m.Update(msg)
	}
	if filepath.Base(m.doc.path) != "c.md" || m.fg != nil || m.msg != "" {
		t.Errorf("showing %s, fg %v, msg %q", m.doc.path, m.fg, m.msg)
	}
	if n := len(renderSlots); n != 0 {
		t.Errorf("%d render slots still taken", n)
	}
	if len(m.history) != 1 { // start.md, once: superseded opens never showed, so they aren't history
		t.Errorf("history %v", m.history)
	}
}

func TestPrefetch(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": sample, "other.md": "# Other\n\nhello\n"})
	other := filepath.Join(dir, "other.md")
	setup := func() *model {
		m := newModel(dir, discover(dir), filepath.Join(dir, "a.md"), defaultSettings())
		send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
		m.focus = filesPane
		press(m, "down") // the cursor rests on other.md
		if m.hover != other {
			t.Fatalf("hover = %q", m.hover)
		}
		return m
	}

	// resting on a file renders it into the cache; opening it is then instant
	m := setup()
	m.Update(prefetchMsg{m.pgen - 1}) // from an earlier hover: ignored
	if m.pf != nil {
		t.Fatal("a stale prefetch started")
	}
	m.Update(prefetchMsg{m.pgen})
	if m.pf == nil {
		t.Fatal("no prefetch started")
	}
	m.Update(m.pf.run())
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.doc.path != other || m.fg != nil || cmd != nil {
		t.Errorf("opening a prefetched file should be instant: %s, fg %v", m.doc.path, m.fg)
	}

	// opening while the prefetch still runs takes it over rather than starting a second render
	m = setup()
	m.Update(prefetchMsg{m.pgen})
	pf := m.pf
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.fg != pf || m.pf != nil {
		t.Fatalf("open should take over the running prefetch")
	}
	settle(m)
	if m.doc.path != other {
		t.Errorf("showing %s", m.doc.path)
	}

	// a prefetch never waits for a slot: it gives up, and an open that took it over renders by itself
	m = setup()
	m.Update(prefetchMsg{m.pgen})
	renderSlots <- struct{}{}
	renderSlots <- struct{}{}
	msg := m.pf.run().(loadedMsg)
	<-renderSlots
	<-renderSlots
	if !errors.Is(msg.err, errBusy) {
		t.Fatalf("busy prefetch: %v", msg.err)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // takes over the prefetch, whose result is errBusy
	if m.fg == nil || m.fg.id != msg.id {
		t.Fatal("open should take over the prefetch")
	}
	m.Update(msg)
	if m.fg == nil || m.fg.id == msg.id {
		t.Fatal("a busy result should start a render of its own")
	}
	settle(m)
	if m.doc.path != other || m.msg != "" {
		t.Errorf("after a busy prefetch: %s %q", m.doc.path, m.msg)
	}
}

// Before the first file has rendered there is no document: only quit works, and nothing panics.
func TestFirstRenderPending(t *testing.T) {
	m := newModel("../testdata", discover("../testdata"), "../testdata/index.md", defaultSettings())
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.doc != nil || !strings.Contains(ansi.Strip(m.View()), "rendering index.md ·") {
		t.Fatalf("view before the first render: %q", m.View())
	}
	for _, k := range []string{"e", "L", "o", "]", "R", "t", "?", "j", "enter"} {
		if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}); k == "e" && cmd != nil {
			t.Error("e started an editor with no file")
		}
	}
	m.Update(tea.MouseMsg{X: 50, Y: 5, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}); cmd == nil {
		t.Error("q should quit while rendering")
	}
	settle(m)
	if m.doc == nil {
		t.Error("the first file never showed")
	}
}

// TestSpinner: the spinner turns only while the render the user waits for runs.
func TestSpinner(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# A\n"})
	m := newModel("", nil, filepath.Join(dir, "a.md"), defaultSettings())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20}) // the render is pending
	if m.fg == nil || !m.spinning {
		t.Fatal("a pending render should start the spinner")
	}
	frame := m.spin.View()
	m.Update(m.spin.Tick())
	if m.spin.View() == frame || !strings.Contains(m.View(), m.spin.View()) {
		t.Errorf("the spinner should turn and show: %q", m.View())
	}
	settle(m)
	if _, cmd := m.Update(m.spin.Tick()); m.spinning || cmd != nil {
		t.Error("the spinner should stop once nothing renders")
	}
}

// TestMessageFade: a message clears after its timer, a newer one outlives an older timer, and errors wait
// for a key.
func TestMessageFade(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": "# A\n"})
	m := newModel("", nil, filepath.Join(dir, "a.md"), defaultSettings())
	send(m, tea.WindowSizeMsg{Width: 80, Height: 20})
	press(m, "R")
	old := m.msgGen
	if m.msg != "already rendered" {
		t.Fatalf("msg %q", m.msg)
	}
	send(m, msgExpireMsg{old})
	if m.msg != "" {
		t.Fatalf("the message should fade: %q", m.msg)
	}
	press(m, "R")
	gen := m.msgGen
	send(m, msgExpireMsg{old})
	if m.msg == "" {
		t.Error("an older timer cleared a newer message")
	}
	send(m, msgExpireMsg{gen})
	send(m, FileModifiedMsg{err: errors.New("boom")})
	send(m, msgExpireMsg{m.msgGen})
	if !strings.Contains(m.msg, "boom") {
		t.Fatalf("an error should stay: %q", m.msg)
	}
	press(m, "j")
	if m.msg != "" {
		t.Errorf("a key should clear the error: %q", m.msg)
	}
}
