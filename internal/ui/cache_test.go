package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/doc"
)

func TestDocCache(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": sample, "other.md": "# Other\n\nhello\n"})
	a := filepath.Join(dir, "a.md")
	m := newModel(dir, discover(dir), a, config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	first := m.doc

	// back to an unchanged file: the same rendered doc
	m.follow("other.md")
	settle(m)
	send(m, kp("backspace"))
	if m.doc != first {
		t.Error("back should reuse the cached render")
	}

	// leaving the theme picker with esc: the cached render, at once, without waiting for the timer
	press(m, "t", "down")
	if m.doc != first {
		t.Fatal("a theme step should not render at once")
	}
	_, cmd := m.Update(kp("esc"))
	if m.doc != first || cmd != nil {
		t.Errorf("esc should show the cached render at once (cmd %v)", cmd)
	}

	// a new width is a different render
	send(m, tea.WindowSizeMsg{Width: 80, Height: 30})
	_, cmd = m.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	send(m, cmd())
	settle(m)
	narrow := m.doc
	if narrow == first {
		t.Fatal("a new width should render again")
	}
	_, cmd = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30}) // back to the old width: cached, no timer
	if m.doc != first || cmd != nil {
		t.Errorf("returning to a cached width should be instant")
	}

	// the file changes on disk: rendered again, and the old render is dropped
	n := m.cache.Len()
	os.WriteFile(a, []byte(sample+"\nmore\n"), 0o644)
	future := time.Now().Add(time.Minute)
	os.Chtimes(a, future, future)
	send(m, FileModifiedMsg{path: a})
	if m.doc == first || m.cache.Len() > n {
		t.Errorf("an edited file should render again and replace its old renders (cache %d -> %d)", n, m.cache.Len())
	}
	m.cache.RemoveIf(func(k docKey) bool { // only looks
		if k.path == a && k.mod != future.UnixNano() {
			t.Errorf("stale render of the edited file kept: %+v", k)
		}
		return false
	})

	// a config reload empties the cache: custom themes may have changed under the same names
	send(m, ConfigReloadedMsg{settings: config.Defaults()})
	if m.cache.Len() != 0 {
		t.Errorf("config reload left %d cached renders", m.cache.Len())
	}

	// the cache never holds more than docCacheSize renders
	for w := range 20 {
		send(m, tea.WindowSizeMsg{Width: 60 + w, Height: 30})
		m.reload()
		settle(m)
	}
	if m.cache.Len() > docCacheSize {
		t.Errorf("cache holds %d renders", m.cache.Len())
	}
}

func TestCacheKeepsSmallDocumentWhenLargeEntryIsUncacheable(t *testing.T) {
	m := newModel("", nil, "", config.Defaults())
	small, large := docKey{path: "recent.md"}, docKey{path: "large.md"}
	m.cache.Put(small, &doc.Doc{Lines: []string{"recent"}})
	m.cache.Put(large, &doc.Doc{Lines: []string{strings.Repeat("x", 33<<20)}})
	if _, ok := m.cache.Get(large); ok {
		t.Error("document larger than the byte budget entered the cache")
	}
	if _, ok := m.cache.Get(small); !ok {
		t.Error("oversized document evicted a small recent document")
	}
}
