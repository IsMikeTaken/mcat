// Package history remembers, per opened path, which file was on screen and where: the heading read
// and the lines past it, so a reopened folder starts where the reader left off.
package history

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"mcat/internal/config"
	"mcat/internal/doc"
)

// History remembers, per file or directory opened from the command line, the file that was open and the
// reader's place in it, so opening the same path again picks up there. It is kept only while
// history.remember is on; turning it off deletes the file. The ? screen shows where it is.

// historyKeep is how many opened paths the history holds; the oldest go first.
const historyKeep = 200

// Place is where a reader was in a file: the heading at or above the top line, which heading with that
// title it is, and how far below it. Top is the top line itself, for a file without headings.
type Place struct {
	File    string `json:"file"`
	Heading string `json:"heading,omitempty"`
	Nth     int    `json:"nth,omitempty"`
	Offset  int    `json:"offset,omitempty"`
	Top     int    `json:"top"`
	Seen    int64  `json:"seen"` // unix seconds, to drop the oldest
}

// PlaceOf is where top is in d.
func PlaceOf(d *doc.Doc, top int) Place {
	p, at := Place{Top: top}, -1
	for i, h := range d.Headings {
		if h.Line <= top {
			at = i
		}
	}
	if at < 0 {
		return p
	}
	h := d.Headings[at]
	p.Heading, p.Offset = h.Title, top-h.Line
	for _, o := range d.Headings[:at] {
		if o.Title == h.Title {
			p.Nth++
		}
	}
	return p
}

// Line finds p in d again: as far below the same heading as before, or the top line when it is gone.
func (p Place) Line(d *doc.Doc) int {
	if p.Heading == "" {
		return p.Top
	}
	nth := p.Nth
	for _, h := range d.Headings {
		if h.Title == p.Heading {
			if nth == 0 {
				return h.Line + p.Offset
			}
			nth--
		}
	}
	return p.Top
}

// Path is history/history.json beside the global config.
func Path() string {
	if p := config.Path(); p != "" {
		return filepath.Join(filepath.Dir(p), "history", "history.json")
	}
	return ""
}

// Read never fails: a missing or broken file is an empty history.
func Read(path string) map[string]Place {
	h := map[string]Place{}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &h)
	}
	if h == nil { // the file held null
		h = map[string]Place{}
	}
	return h
}

// Save records p for the opened path, keeping the newest historyKeep entries.
func Save(path, opened string, p Place) error {
	lock, err := lockHistory(path)
	if err != nil {
		return err
	}
	defer lock.Close()
	h := Read(path)
	p.Seen = time.Now().Unix()
	h[opened] = p
	if len(h) > historyKeep {
		keys := slices.SortedFunc(maps.Keys(h), func(a, b string) int { return cmp.Compare(h[b].Seen, h[a].Seen) })
		for _, k := range keys[historyKeep:] {
			delete(h, k)
		}
	}
	b, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteAtomic(path, append(b, '\n'))
}

// Forget deletes the history file and its folder when that is left empty, so opting out leaves
// nothing behind. removed says whether there was a file.
func Forget(path string) (removed bool, err error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		// A writer takes the sidecar lock before creating history. If neither
		// exists, opt-out has nothing to delete and need not create a lock.
		if _, err := os.Stat(lockPath(path)); errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
	}
	lock, err := lockHistory(path)
	if err != nil {
		return false, err
	}
	defer lock.Close()
	err = os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err == nil {
		os.Remove(filepath.Dir(path)) // fails, and keeps it, when anything else is in it
	}
	return err == nil, err
}

func lockPath(path string) string { return filepath.Dir(path) + ".lock" }

// The sidecar lives outside the removable history directory and survives replacement.
func lockHistory(path string) (*os.File, error) {
	sidecar := lockPath(path)
	if err := os.MkdirAll(filepath.Dir(sidecar), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(sidecar, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
