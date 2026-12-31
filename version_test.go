package main

import (
	"os"
	"strings"
	"testing"
)

// The version and the Go version are written down in more than one place. They must agree.
func TestDocsNameTheVersion(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var goVersion string
	for line := range strings.Lines(read("go.mod")) {
		if v, ok := strings.CutPrefix(line, "go "); ok {
			goVersion = strings.TrimSpace(v)
		}
	}
	for path, want := range map[string][]string{
		"README.md":                      {"release-v" + version + "-", "mcat_" + version + "_linux_amd64.tar.gz", "go-" + goVersion + "-", "Go `" + goVersion + "`"},
		"CHANGELOG.md":                   {"## [" + version + "] - ", "releases/tag/v" + version},
		"docs/guides/getting-started.md": {"mcat_" + version + "_windows_amd64.zip", "`" + goVersion + "`"},
		"docs/development.md":            {"`" + goVersion + "`"},
		".github/CONTRIBUTING.md":        {"`" + goVersion + "`"},
	} {
		text := read(path)
		for _, s := range want {
			if !strings.Contains(text, s) {
				t.Errorf("%s doesn't have %q", path, s)
			}
		}
	}
}
