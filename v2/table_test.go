package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestTables(t *testing.T) {
	dir := t.TempDir()
	md := "Intro.\n\n| Option | Size | Notes |\n|:--|--:|:-:|\n| `max_width` | 88 | a **long** note that has to wrap when the measure is narrow, see [docs](d.md) |\n| x | 1024 | |\n\n" +
		"> | in | quote |\n> |---|---|\n> | a | b |\n\nafter\n"
	write(t, dir, map[string]string{"t.md": md})
	for _, width := range []int{40, 80, 120} {
		d, err := loadAt(filepath.Join(dir, "t.md"), width, false)
		if err != nil {
			t.Fatal(err)
		}
		all := strings.Join(d.plain, "\n")
		for _, want := range []string{"Option", "max_width", "──────", "Intro.", "after", "docs"} {
			if !strings.Contains(all, want) {
				t.Errorf("width %d: missing %q in\n%s", width, want, all)
			}
		}
		if strings.Contains(all, "MARKCODEBLOCK") || strings.Contains(all, "|") || strings.Contains(all, "┼") {
			t.Errorf("width %d: placeholder, pipes or a glamour grid left in\n%s", width, all)
		}
		var quoted, sized bool
		for _, l := range d.plain {
			if ansi.StringWidth(l) > width {
				t.Errorf("width %d: line too wide (%d): %q", width, ansi.StringWidth(l), l)
			}
			quoted = quoted || strings.Contains(l, "▎ in")
			// Size is right-aligned: 88 ends where 1024 ends
			if i := strings.Index(l, "88"); i >= 0 && strings.Contains(all, "1024") {
				for _, o := range d.plain {
					if j := strings.Index(o, "1024"); j >= 0 && j+4 == i+2 {
						sized = true
					}
				}
			}
		}
		if !quoted || !sized {
			t.Errorf("width %d: quote kept %v, right-aligned %v\n%s", width, quoted, sized, all)
		}
		if l := d.links; len(l) == 0 || l[0].target != "d.md" {
			t.Errorf("width %d: the link in a cell is not followable: %v", width, l)
		}
	}
}

func TestCarry(t *testing.T) {
	got := carry([]string{"\x1b[1mab", "cd\x1b[m x", "ef"})
	if want := []string{"\x1b[1mab", "\x1b[1mcd\x1b[m x", "ef"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("carry: %q", got)
	}
}
