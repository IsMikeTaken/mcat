package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestLRU(t *testing.T) {
	c := newLRU[string, int](2)
	c.put("a", 1)
	c.put("b", 2)
	c.get("a")    // a is now the most recent
	c.put("c", 3) // so b goes
	if _, ok := c.get("b"); ok || c.len() != 2 {
		t.Errorf("b should be evicted, len %d", c.len())
	}
	if v, ok := c.get("a"); !ok || v != 1 {
		t.Errorf("a = %v %v", v, ok)
	}
	c.put("a", 10) // replace, no growth
	if v, _ := c.get("a"); v != 10 || c.len() != 2 {
		t.Errorf("replace: %v len %d", v, c.len())
	}
	c.removeIf(func(k string) bool { return k == "a" })
	if _, ok := c.get("a"); ok || c.len() != 1 {
		t.Error("removeIf")
	}
	c.clear()
	if c.len() != 0 {
		t.Error("clear")
	}

	// safe from many goroutines (run with -race)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 200 {
				k := fmt.Sprint(i % 5)
				c.put(k, g)
				c.get(k)
				if i%50 == 0 {
					c.removeIf(func(string) bool { return false })
				}
			}
		})
	}
	wg.Wait()
	if c.len() > 2 {
		t.Errorf("grew past its size: %d", c.len())
	}
}

func TestDocCache(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.md": sample, "other.md": "# Other\n\nhello\n"})
	a := filepath.Join(dir, "a.md")
	m := newModel(dir, discover(dir), a, defaultSettings())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	first := m.doc

	// back to an unchanged file: the same rendered doc
	m.follow("other.md")
	settle(m)
	send(m, tea.KeyMsg{Type: tea.KeyBackspace})
	if m.doc != first {
		t.Error("back should reuse the cached render")
	}

	// leaving the theme picker with esc: the cached render, at once, without waiting for the timer
	press(m, "t", "down")
	if m.doc != first {
		t.Fatal("a theme step should not render at once")
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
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
	n := m.cache.len()
	os.WriteFile(a, []byte(sample+"\nmore\n"), 0o644)
	future := time.Now().Add(time.Minute)
	os.Chtimes(a, future, future)
	send(m, FileModifiedMsg{path: a})
	if m.doc == first || m.cache.len() > n {
		t.Errorf("an edited file should render again and replace its old renders (cache %d -> %d)", n, m.cache.len())
	}
	for k := range m.cache.items {
		if k.path == a && k.mod != future.UnixNano() {
			t.Errorf("stale render of the edited file kept: %+v", k)
		}
	}

	// a config reload empties the cache: custom themes may have changed under the same names
	send(m, ConfigReloadedMsg{settings: defaultSettings()})
	if m.cache.len() != 0 {
		t.Errorf("config reload left %d cached renders", m.cache.len())
	}

	// the cache never holds more than docCacheSize renders
	for w := range 20 {
		send(m, tea.WindowSizeMsg{Width: 60 + w, Height: 30})
		m.reload()
		settle(m)
	}
	if m.cache.len() > docCacheSize {
		t.Errorf("cache holds %d renders", m.cache.len())
	}
}

// len is how many entries the cache holds; only tests ask.
func (c *lru[K, V]) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}
