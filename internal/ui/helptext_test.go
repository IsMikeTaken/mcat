package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/config"
)

// TestCliHelp: --help names every option, the version, the files and the environment, and fits 80 columns.
func TestCliHelp(t *testing.T) {
	h := ansi.Strip(cliHelp())
	for _, want := range []string{version, "-c, --config", "-g, --global", "-v, --version", "-h, --help", "--  ",
		"MCAT_CONFIG", "NO_COLOR", "EDITOR", config.TildePath(config.Path()), config.Local, "history.json"} {
		if !strings.Contains(h, want) {
			t.Errorf("--help has no %q", want)
		}
	}
	for l := range strings.SplitSeq(h, "\n") {
		if ansi.StringWidth(l) > 80 {
			t.Errorf("wider than 80 columns: %q", l)
		}
	}
}
