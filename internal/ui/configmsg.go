package ui

// Config messages: the UI reloads and saves the config through these, off its own loop.

import (
	tea "charm.land/bubbletea/v2"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/history"
)

// ConfigReloadedMsg carries a freshly read config into Update.
type ConfigReloadedMsg struct {
	settings config.Settings
	warnings []string
}

// reloadConfig reads the config off the UI loop and hands the result to Update.
func reloadConfig() tea.Msg {
	s, w := config.Load(config.Files()...)
	s.File, s.HistoryFile, s.BookmarksFile = config.Target(), history.Path(), history.BookmarksPath()
	return ConfigReloadedMsg{s, w}
}

// ConfigSavedMsg reports a remembered setting written to the config, or why it couldn't be.
type ConfigSavedMsg struct {
	what, path string
	err        error
	forget     string // a file whose session settings were just saved: reload the config for it
}
