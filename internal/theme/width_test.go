package theme

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Width is a shortcut for ansi.StringWidth and must never disagree with it.
func FuzzWidth(f *testing.F) {
	for _, s := range []string{
		"", "plain text", "│ ╭──╮ ▌▎━ · … •", "\x1b[38;2;1;2;3mred\x1b[0m│", "\x1b[4:3mx\x1b[m",
		"é", "e\u0301", "│\u0301", "a\u200d", "⚠\ufe0f", "日本語", "👩‍👩‍👧", "🇳🇱", "tab\there", "del\x7f", "nl\nx",
		"\x1b]8;;http://x\x07link\x1b]8;;\x07", "\x1b", "\x1b[", "\x1b[31", "\x1b[3\x18m", "\x1b[é", "bad\xff\xfe", "\u009b31m",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := Width(s), ansi.StringWidth(s); got != want {
			t.Errorf("Width(%q) = %d, want %d", s, got, want)
		}
	})
}
