package history

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestBookmarks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history", "bookmarks.json")
	if got := Bookmarks(path); len(got) != 0 {
		t.Fatalf("no file holds %v", got)
	}
	add := func(p Place) func([]Place) []Place {
		return func(marks []Place) []Place { return append(marks, p) }
	}
	a, b := Place{File: "a.md", Heading: "Top"}, Place{File: "b.md", Offset: 4}
	for _, p := range []Place{a, b} {
		if _, err := EditBookmarks(path, add(p)); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := Bookmarks(path), []Place{a, b}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	left, err := EditBookmarks(path, func(marks []Place) []Place { return marks[1:] })
	if want := []Place{b}; err != nil || !reflect.DeepEqual(left, want) || !reflect.DeepEqual(Bookmarks(path), want) {
		t.Errorf("after removing one: %v %v, on disk %v", left, err, Bookmarks(path))
	}
	write(t, filepath.Dir(path), map[string]string{"bookmarks.json": "{broken"})
	if got := Bookmarks(path); len(got) != 0 {
		t.Errorf("a broken file holds %v", got)
	}
}

// The places live beside the config, so MCAT_CONFIG moves them too.
func TestPaths(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MCAT_CONFIG", filepath.Join(dir, "c.yaml"))
	if got, want := Path(), filepath.Join(dir, "history", "history.json"); got != want {
		t.Errorf("history: got %s, want %s", got, want)
	}
	if got, want := BookmarksPath(), filepath.Join(dir, "history", "bookmarks.json"); got != want {
		t.Errorf("bookmarks: got %s, want %s", got, want)
	}
}
