package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestCliHelp: --help names every option, the version, the files and the environment, and fits 80 columns.
func TestCliHelp(t *testing.T) {
	h := ansi.Strip(cliHelp())
	for _, want := range []string{version, "-c, --config", "-g, --global", "-v, --version", "-h, --help", "--  ",
		"MARK_CONFIG", "NO_COLOR", "EDITOR", tildePath(configPath()), localConfig, "history.json"} {
		if !strings.Contains(h, want) {
			t.Errorf("--help has no %q", want)
		}
	}
	for _, l := range strings.Split(h, "\n") {
		if ansi.StringWidth(l) > 80 {
			t.Errorf("wider than 80 columns: %q", l)
		}
	}
}
