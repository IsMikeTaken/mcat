package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"mark2/internal/config"
	"mark2/internal/doc"
)

func TestLintInUI(t *testing.T) {
	m := newModel("../testdata", discover("../testdata"), "../testdata/edge-cases/broken.md", config.Defaults())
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
	clean := newModel("../testdata", discover("../testdata"), "../testdata/guide/getting-started.md", config.Defaults())
	send(clean, tea.WindowSizeMsg{Width: 120, Height: 30})
	press(clean, "L")
	if clean.linting || !strings.Contains(clean.msg, "no issues") {
		t.Errorf("clean file: linting=%v msg=%q issues=%v", clean.linting, clean.msg, clean.issues)
	}
}

// The README, docs/ and the mermaid gallery are docs people read first; keep them lint-clean.
func TestDocsLintClean(t *testing.T) {
	for _, f := range slices.Concat([]string{"../README.md"}, discoverIn(t, "../docs"), discoverIn(t, "../testdata/mermaid")) {
		if issues, err := doc.Lint(f); err != nil || len(issues) != 0 {
			t.Errorf("%s: %v %v", f, err, issues)
		}
	}
}
