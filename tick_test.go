package main

import (
	"os"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Timers fire at once in tests: helpers that run a command would otherwise sleep through every delay.
func TestMain(m *testing.M) {
	tick = func(_ time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(time.Now()) }
	}
	os.Exit(m.Run())
}
