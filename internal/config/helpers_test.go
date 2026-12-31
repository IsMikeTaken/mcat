package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/IsMikeTaken/mcat/internal/theme"
)

func write(t *testing.T, dir string, files map[string]string) {
	for name, body := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

var emberTokens = *theme.Builtin["ember"].Tokens

func loadConfigFrom(t *testing.T, yaml string) (Settings, []string) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"c.yaml": yaml})
	return Load(filepath.Join(dir, "c.yaml"))
}
