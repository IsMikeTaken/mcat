package doc

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"mark/internal/theme"
)

// Tests and benchmarks draw as for a colour terminal, as the viewer's own do (perf_test.go in main).
func init() { lipgloss.SetColorProfile(termenv.TrueColor) }

const (
	small    = "../../../testdata/guide/getting-started.md"    // 39 lines of prose
	diagrams = "../../../testdata/mermaid/process-and-flow.md" // 5 mermaid diagrams
	stress   = "../../../testdata/edge-cases/stress-long.md"   // 1065 lines, 12 diagrams, tables and code
)

const sample = "# Title\n\nIntro with [the other](other.md) file.\n\n## Sub `x` **b**\n\nJump [up](#title) or visit <https://x.com>.\n\n```mermaid\ngraph LR\nA --> B\n```\n\n```go\nx := 1\n```\n"

func write(t *testing.T, dir string, files map[string]string) {
	for name, body := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// optsNow is the options for a render at width in the default theme.
func optsNow(width int, full bool) Opts {
	return Opts{Width: width, Full: full, Limit: RenderLimit, Styles: theme.NewStyles(theme.Builtin["monochrome"]), Profile: lipgloss.ColorProfile()}
}

// loadAt renders path at width in the default theme.
func loadAt(path string, width int, full bool) (*Doc, error) {
	return Load(context.Background(), path, optsNow(width, full))
}

// discoverIn lists the files under dir the viewer can show, as paths.
func discoverIn(t *testing.T, dir string) []string {
	var out []string
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && Supported(p) {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
