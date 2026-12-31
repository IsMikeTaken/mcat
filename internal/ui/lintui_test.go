package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/doc"
)

func TestLintInUI(t *testing.T) {
	m := newModel("testdata", discover("testdata"), "testdata/edge-cases/broken.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 120, Height: 30})
	press(m, "L")
	if !m.linting || len(m.issues) == 0 || !strings.Contains(ansi.Strip(m.view()), "Lint ·") {
		t.Fatalf("lint overlay not shown: %v %q", m.linting, m.msg)
	}
	// pick the unclosed fence issue (last) and jump to it
	for range m.issues {
		press(m, "down")
	}
	is := m.issues[m.lintCur]
	press(m, "enter")
	if m.linting || !m.selected || !strings.Contains(m.msg, fmt.Sprintf("line %d", is.Line)) {
		t.Fatalf("enter did not jump: %q", m.msg)
	}
	if !strings.Contains(m.doc.Plain[m.selA.Line], "▎ python") { // the fence line renders as the block's label
		t.Errorf("jumped to %q for %v", m.doc.Plain[m.selA.Line], is)
	}
	clean := newModel("testdata", discover("testdata"), "testdata/guide/getting-started.md", config.Defaults())
	send(clean, tea.WindowSizeMsg{Width: 120, Height: 30})
	press(clean, "L")
	if clean.linting || !strings.Contains(clean.msg, "no issues") {
		t.Errorf("clean file: linting=%v msg=%q issues=%v", clean.linting, clean.msg, clean.issues)
	}
}

// The README, docs/ and the mermaid gallery are docs people read first; keep them lint-clean.
func TestDocsLintClean(t *testing.T) {
	for _, f := range slices.Concat([]string{"README.md"}, discoverIn("docs"), discoverIn("testdata/mermaid")) {
		if !doc.IsMarkdown(f) {
			continue
		}
		if issues, err := doc.Lint(t.Context(), f); err != nil || len(issues) != 0 {
			t.Errorf("%s: %v %v", f, err, issues)
		}
	}
}

func TestLintWaitsForBackgroundResults(t *testing.T) {
	m := newModel("", nil, "testdata/edge-cases/broken.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 25})
	_, work := m.Update(kp("L"))
	if work == nil || m.linting {
		t.Fatal("lint populated its overlay on the UI loop")
	}
}

func TestLintIgnoresResultsFromPreviousDocument(t *testing.T) {
	m := newModel("", nil, "testdata/edge-cases/broken.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 25})
	m.Update(kp("L"))
	old := m.lintJob.run()
	m.open("testdata/guide/getting-started.md", how{})
	settle(m)
	m.Update(old)
	if m.linting {
		t.Fatal("the old lint results opened over a different document")
	}
}

func TestFinishedLintDoesNotInterruptFind(t *testing.T) {
	m := newModel("", nil, "testdata/edge-cases/broken.md", config.Defaults())
	send(m, tea.WindowSizeMsg{Width: 100, Height: 25})
	m.Update(kp("L"))
	work := m.lintJob
	m.Update(kp("/"))
	m.Update(work.run())
	m.Update(kp("e"))
	if m.linting || m.find.Value() != "e" {
		t.Fatal("lint completion intercepted a character typed into Find")
	}
	m.Update(kp("esc"))
	if !m.linting {
		t.Fatal("finished lint results were lost after closing Find")
	}
}

func TestLintKeepsFindingVisible(t *testing.T) {
	m := newModel("", nil, "testdata/edge-cases/broken.md", config.Defaults())
	for _, width := range []int{40, 60, 100} {
		send(m, tea.WindowSizeMsg{Width: width, Height: 22})
		m.showLint([]doc.Issue{{Line: 27, Rule: strings.Repeat("long-rule-", 8), Text: "Trailing reference in the final paragraph"}}, nil)
		m.view()
		if m.panel.widths[2] < 10 || m.panel.widths[2] <= m.panel.widths[1] {
			t.Fatalf("%d columns: %v", width, m.panel.widths)
		}
		m.panel.detailOffset = m.panel.detailMax
		if v := ansi.Strip(m.lintBox()); !strings.Contains(v, "paragraph") {
			t.Fatalf("detail hidden at %d columns: %s", width, v)
		}
		m.linting = false
	}
}
