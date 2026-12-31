package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/history"
)

func TestConfigUsesMcatPaths(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("MCAT_CONFIG", "")
	t.Setenv("MARK_CONFIG", filepath.Join(home, "legacy.yaml"))
	write(t, home, map[string]string{"legacy.yaml": "layout: {sidebar_width: 65}"})
	t.Chdir(project)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"mark/config.yaml": "layout: {sidebar_width: 57}", "mcat/config.yaml": "layout: {sidebar_width: 33}"})
	write(t, project, map[string]string{".mark.yaml": "layout: {sidebar_width: 61}"})
	settings, warnings := config.Load(config.Files()...)
	if len(warnings) != 0 || settings.SidebarWidth != 33 {
		t.Fatalf("mcat global config should win over legacy files: width %d, warnings %v", settings.SidebarWidth, warnings)
	}
	write(t, project, map[string]string{".mcat.yaml": "layout: {sidebar_width: 38}"})
	settings, warnings = config.Load(config.Files()...)
	if len(warnings) != 0 || settings.SidebarWidth != 38 {
		t.Fatalf("mcat local config should override its global config: width %d, warnings %v", settings.SidebarWidth, warnings)
	}
	draft, _ := editorFiles(filepath.Join(project, ".mcat.yaml"))
	base := filepath.Join(dir, "mcat") + string(filepath.Separator)
	for _, path := range []string{draft, history.Path()} {
		if !strings.HasPrefix(path, base) {
			t.Errorf("state path %q should be in %q", path, base)
		}
	}
}
