package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"mark2/internal/config"
	"mark2/internal/doc"
)

// History remembers, per file or directory opened from the command line, the file that was open and the
// reader's place in it, so opening the same path again picks up there. It is kept only while
// history.remember is on; turning it off deletes the file. The ? screen shows where it is.

// historyKeep is how many opened paths the history holds; the oldest go first.
const historyKeep = 200

// place is where a reader was in a file: the heading at or above the top line, which heading with that
// title it is, and how far below it. Top is the top line itself, for a file without headings.
type place struct {
	File    string `json:"file"`
	Heading string `json:"heading,omitempty"`
	Nth     int    `json:"nth,omitempty"`
	Offset  int    `json:"offset,omitempty"`
	Top     int    `json:"top"`
	Seen    int64  `json:"seen"` // unix seconds, to drop the oldest
}

// placeOf is where top is in d.
func placeOf(d *doc.Doc, top int) place {
	p, at := place{Top: top}, -1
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

// line finds p in d again: as far below the same heading as before, or the top line when it is gone.
func (p place) line(d *doc.Doc) int {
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

// historyPath is history/history.json beside the global config.
func historyPath() string {
	if p := config.Path(); p != "" {
		return filepath.Join(filepath.Dir(p), "history", "history.json")
	}
	return ""
}

// readHistory never fails: a missing or broken file is an empty history.
func readHistory(path string) map[string]place {
	h := map[string]place{}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &h)
	}
	if h == nil { // the file held null
		h = map[string]place{}
	}
	return h
}

// saveHistory records p for the opened path, keeping the newest historyKeep entries.
func saveHistory(path, opened string, p place) error {
	h := readHistory(path)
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

// forgetHistory deletes the history file and its folder when that is left empty, so opting out leaves
// nothing behind. removed says whether there was a file.
func forgetHistory(path string) (removed bool, err error) {
	err = os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err == nil {
		os.Remove(filepath.Dir(path)) // fails, and keeps it, when anything else is in it
	}
	return err == nil, err
}
