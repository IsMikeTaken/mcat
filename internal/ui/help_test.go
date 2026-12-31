package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/config"
)

func helpText(m *model, w int) string { return ansi.Strip(strings.Join(m.helpLines(w), "\n")) }

// The ? screen starts with the section it was opened from, marked, then Everywhere.
func TestHelpStartsWhereYouAre(t *testing.T) {
	for _, c := range []struct {
		pane  string
		first string
	}{{"1", "FILES"}, {"2", "CONTENTS"}, {"3", "DOCUMENT"}} {
		m := newModel("testdata", discover("testdata"), "testdata/index.md", config.Defaults())
		send(m, tea.WindowSizeMsg{Width: 100, Height: 200})
		press(m, c.pane, "?")
		lines := strings.Split(helpText(m, 60), "\n")
		if !strings.HasPrefix(lines[0], c.first+"  you are here") {
			t.Errorf("pane %s: help starts %q", c.pane, lines[0])
		}
		if i := strings.Index(strings.Join(lines, "\n"), "EVERYWHERE"); i < 0 || i > strings.Index(strings.Join(lines, "\n"), "MOUSE") {
			t.Errorf("pane %s: Everywhere should come right after the current section", c.pane)
		}
		if !strings.Contains(ansi.Strip(m.view()), "Keys · ") {
			t.Errorf("pane %s: help title doesn't name the section", c.pane)
		}
	}
}

// Every key that can be rebound shows up on the ? screen: a key that isn't shown can't be learned.
func TestHelpShowsEveryAction(t *testing.T) {
	m := newModel("", nil, "testdata/index.md", config.Defaults())
	text := helpText(m, 1000)
	for name, b := range m.keys.Actions() {
		if !strings.Contains(text, b.Help().Key) {
			t.Errorf("action %s (%s) is not on the help screen", name, b.Help().Key)
		}
	}
	for _, s := range []string{"FIND", "LINK LIST", "LINT LIST", "THEME PICKER", "MOUSE"} {
		if !strings.Contains(text, s) {
			t.Errorf("no %s section", s)
		}
	}
}

func TestHelpScrollsAndPacks(t *testing.T) {
	m := newModel("", nil, "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 60, Height: 20})
	press(m, "?")
	if len(m.fullHelp) <= m.helpH() {
		t.Fatalf("help fits in %d rows; the test needs it not to", m.helpH())
	}
	press(m, "down", "down")
	if m.helpView.YOffset() != 2 {
		t.Errorf("down: helpTop %d", m.helpView.YOffset())
	}
	press(m, "G")
	if m.helpView.YOffset() != len(m.fullHelp)-m.helpH() {
		t.Errorf("G: helpTop %d, want the last page at %d", m.helpView.YOffset(), len(m.fullHelp)-m.helpH())
	}
	if rows := strings.Split(m.view(), "\n"); len(rows) != 20 {
		t.Errorf("scrolled help: %d rows", len(rows))
	}
	press(m, "?")
	if m.showHelp {
		t.Error("? should close the help")
	}
	if narrow, wide := len(m.helpLines(50)), len(m.helpLines(200)); wide >= narrow {
		t.Errorf("a wide screen should pack sections into columns: %d lines at 200, %d at 50", wide, narrow)
	}
}

// Help scrolled to its end stays in range when a wider screen packs it into fewer lines.
func TestHelpScrolledThenWider(t *testing.T) {
	m := newModel("", nil, "testdata/index.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 60, Height: 20})
	press(m, "?", "G")
	send(m, tea.WindowSizeMsg{Width: 250, Height: 60})
	if m.helpView.YOffset() > max(len(m.fullHelp)-m.helpH(), 0) {
		t.Fatalf("helpTop %d past %d lines", m.helpView.YOffset(), len(m.fullHelp))
	}
	m.View()
}
