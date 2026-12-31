package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/history"
)

func TestConfigPaths(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} { // what the systems build the folder from
		t.Setenv(name, home)
	}
	t.Setenv("MCAT_CONFIG", "")
	t.Chdir(project)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{"mcat/config.yaml": "layout: {sidebar_width: 33}"})
	settings, warnings := config.Load(config.Files()...)
	if len(warnings) != 0 || settings.SidebarWidth != 33 {
		t.Fatalf("the global config isn't read: width %d, warnings %v", settings.SidebarWidth, warnings)
	}
	write(t, project, map[string]string{".mcat.yaml": "layout: {sidebar_width: 38}"})
	settings, warnings = config.Load(config.Files()...)
	if len(warnings) != 0 || settings.SidebarWidth != 38 {
		t.Fatalf("the local config should win over the global one: width %d, warnings %v", settings.SidebarWidth, warnings)
	}
	draft, _ := editorFiles(filepath.Join(project, ".mcat.yaml"))
	base := filepath.Join(dir, "mcat") + string(filepath.Separator)
	for _, path := range []string{draft, history.Path()} {
		if !strings.HasPrefix(path, base) {
			t.Errorf("state path %q should be in %q", path, base)
		}
	}
}
