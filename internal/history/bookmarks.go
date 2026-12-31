package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/IsMikeTaken/mcat/internal/config"
)

// Bookmarks are places the reader asked to keep. They live beside the history but are not part of it:
// turning history.remember off leaves them.

// BookmarksPath is history/bookmarks.json beside the global config.
func BookmarksPath() string {
	if p := Path(); p != "" {
		return filepath.Join(filepath.Dir(p), "bookmarks.json")
	}
	return ""
}

// Bookmarks never fails: a missing or broken file holds none.
func Bookmarks(path string) []Place {
	var marks []Place
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &marks)
	}
	return marks
}

// EditBookmarks replaces the bookmarks with what change returns, one writer at a time, and returns them.
func EditBookmarks(path string, change func([]Place) []Place) ([]Place, error) {
	lock, err := lockHistory(path)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	marks := change(Bookmarks(path))
	b, err := json.MarshalIndent(marks, "", "  ")
	if err != nil {
		return nil, err
	}
	return marks, config.WriteAtomic(path, append(b, '\n'))
}

// Add puts p last, unless the same place is already there.
func Add(marks []Place, p Place) []Place {
	for _, m := range marks {
		if m.File == p.File && m.Heading == p.Heading && m.Nth == p.Nth && m.Offset == p.Offset && m.Top == p.Top {
			return marks
		}
	}
	p.Seen = time.Now().Unix()
	return append(marks, p)
}
