package ui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/IsMikeTaken/mcat/internal/config"
)

// missingThemePrompt is the question whether to remove the themes that can't be shown.
func (m *model) missingThemePrompt() *huh.Confirm {
	if m.orphanPrompt == nil {
		m.orphanPrompt = decision("Remove", "Keep", false, styles)
	}
	return m.orphanPrompt
}

// orphanKey answers the missing-themes question: y removes them from the config files (and deletes
// broken theme files), then reads the config again; n or esc leaves them for next time.
func (m *model) orphanKey(k tea.KeyMsg) tea.Cmd {
	switch decisionKey(m.missingThemePrompt(), k, "y", "n") {
	case "y":
		n := len(m.orphans)
		err := config.RemoveOrphans(m.orphans)
		m.orphans = nil
		if err != nil {
			m.msg = styles.Error.Wrap("✗ " + err.Error())
		} else {
			m.msg = styles.Success.Wrap("✓ ") + fmt.Sprintf("removed %d missing theme(s) from your config", n)
		}
		return reloadConfig
	case "n", "esc":
		m.orphans = nil
		m.msg = "kept the missing themes; the default theme is shown"
	}
	return nil
}
