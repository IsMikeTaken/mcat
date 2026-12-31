package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/config"
)

// TestLayoutMatrix renders every screen at small to very wide sizes: exactly the terminal's height, no line
// wider than the terminal, no panic.
func TestLayoutMatrix(t *testing.T) {
	screens := []struct {
		name string
		keys []string
	}{
		{"document", nil},
		{"files", []string{"1"}},
		{"help", []string{"?"}},
		{"theme picker", []string{"t"}},
		{"lint", []string{"L"}},
		{"links", []string{"o"}},
		{"find", []string{"/", "a"}},
		{"heading jump", []string{"#"}},
	}
	for _, size := range [][2]int{{40, 12}, {60, 20}, {80, 24}, {120, 40}, {200, 50}} {
		for _, sc := range screens {
			t.Run(fmt.Sprintf("%dx%d %s", size[0], size[1], sc.name), func(t *testing.T) {
				m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
				send(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				press(m, sc.keys...)
				lines := strings.Split(m.view(), "\n")
				if len(lines) != size[1] {
					t.Errorf("%d lines, want %d", len(lines), size[1])
				}
				for i, l := range lines {
					if w := ansi.StringWidth(l); w > size[0] {
						t.Errorf("line %d is %d wide: %q", i, w, ansi.Strip(l))
					}
				}
			})
		}
	}
}
