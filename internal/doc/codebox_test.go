package doc

import (
	"context"
	"fmt"
	"hash/fnv"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/IsMikeTaken/mcat/internal/theme"
)

func TestCodeBoxes(t *testing.T) {
	dir := t.TempDir()
	md := sample + "\n```\n  keep   spaces\n```\n\n1. Step:\n\n   ```bash\n   echo in-list\n   ```\n\n> ```text\n> in quote\n> ```\nafter quote\n\n```python\nnever closed\n"
	write(t, dir, map[string]string{"c.md": md})
	for _, width := range []int{30, 60, 100} {
		d, err := loadAt(filepath.Join(dir, "c.md"), width, false)
		if err != nil {
			t.Fatal(err)
		}
		all := strings.Join(d.Plain, "\n")
		for _, want := range []string{"▎ go", "▎ mermaid", "▎ code", "▎ bash", "▎ ▎ text", "▎ python", "┌", "  keep   spaces", "echo in-list", "never closed", "after quote"} {
			if !strings.Contains(all, want) {
				t.Errorf("width %d: missing %q in\n%s", width, want, all)
			}
		}
		if strings.Contains(all, "Step:│") || strings.Count(all, "Step:") != 1 {
			t.Errorf("width %d: list text repeated beside its box\n%s", width, all)
		}
		if strings.Contains(all, "MARKCODEBLOCK") || strings.Contains(all, "```") {
			t.Errorf("width %d: placeholder or raw fence left in\n%s", width, all)
		}
		for _, l := range d.Plain {
			if ansi.StringWidth(l) > width {
				t.Errorf("width %d: line too wide (%d): %q", width, ansi.StringWidth(l), l)
			}
		}
		// every row of a box, borders included, is as wide as its top edge
		for i, l := range d.Plain {
			j := strings.Index(l, "╭─")
			if j < 0 {
				continue
			}
			w := ansi.StringWidth(l[j:])
			for k := i + 1; k < len(d.Plain); k++ {
				row := d.Plain[k]
				left := ansi.StringWidth(l[:j])
				if ansi.StringWidth(row) < left+w {
					t.Errorf("width %d: box row %d is narrower than its top edge:\n%s\n%s", width, k, l, row)
					break
				}
				if r := ansi.Cut(row, left, left+w); strings.HasPrefix(r, "╰") {
					if ansi.StringWidth(strings.TrimRight(r, " ")) != w {
						t.Errorf("width %d: box bottom %q doesn't match top %q", width, r, l[j:])
					}
					break
				}
			}
		}
	}
}

func TestMermaidKinds(t *testing.T) {
	for src, want := range map[string]string{
		"graph LR\nA-->B": "graph", "%% note\nsequenceDiagram\n": "sequenceDiagram",
		"---\ntitle: T\n---\npie\n": "pie", "": "empty",
	} {
		if got := mermaidKind(src); got != want {
			t.Errorf("mermaidKind(%q) = %q, want %q", src, got, want)
		}
	}
	st := theme.NewStyles(theme.Builtin["ember"], false, false)
	box := strings.Join(codeBlock{lang: "mermaid", code: "pie title Pets\n  \"Dogs\" : 3\n"}.draw(st.Syntax).box(40, &st), "\n")
	if !strings.Contains(ansi.Strip(box), "mermaid · pie") || !strings.Contains(box, `"Dogs" : 3`) {
		t.Errorf("pie should show as labelled source:\n%s", box)
	}
}

func TestDiagramCache(t *testing.T) {
	Drawings.Clear()
	src := "graph LR\nA --> B\n"
	out, ok := drawMermaid(src)
	if !ok || !strings.Contains(out, "A") || Drawings.Len() != 1 {
		t.Fatalf("first draw: ok=%v cached=%d\n%s", ok, Drawings.Len(), out)
	}
	again, _ := drawMermaid(src)
	if again != out || Drawings.Len() != 1 {
		t.Errorf("second draw should come from the cache")
	}
	// a different source under the same hash must be drawn, not served the cached drawing
	h := fnv.New64a()
	h.Write([]byte(src))
	Drawings.Put(h.Sum64(), drawing{src: "graph LR\nX --> Y\n", out: "WRONG", ok: true})
	if got, _ := drawMermaid(src); got != out {
		t.Errorf("hash collision served another diagram: %q", got)
	}
	drawMermaid("graph LR\nA -->\n") // a broken diagram may or may not draw; it must not panic
	// the theme only touches the frame: the same drawing shows in every theme
	c := codeBlock{lang: "mermaid", code: src}
	for _, th := range []string{"orchid", "harbor-light"} {
		if d := c.draw(theme.Builtin[th].Syntax()); d.body != out || d.label != "mermaid" {
			t.Errorf("%s: drawing changed with the theme", th)
		}
	}
}

func TestDrawAllMatchesSequential(t *testing.T) {
	var blocks []codeBlock
	for i := range 40 {
		blocks = append(blocks, codeBlock{lang: "go", code: fmt.Sprintf("x := %d\n", i)}, codeBlock{lang: "mermaid", code: fmt.Sprintf("graph LR\nA%d --> B\n", i)}, codeBlock{lang: "", code: "plain"})
	}
	got := drawAll(context.Background(), blocks, theme.Builtin["monochrome"].Syntax())
	for i, b := range blocks {
		if want := b.draw(theme.Builtin["monochrome"].Syntax()); got[i] != want {
			t.Fatalf("block %d: parallel %+v, sequential %+v", i, got[i], want)
		}
	}
	if len(drawAll(context.Background(), nil, theme.Builtin["monochrome"].Syntax())) != 0 {
		t.Error("no blocks should draw nothing")
	}
}

// Text that looks like a placeholder is the document's own: it stays text and never crashes the render.
func TestPlaceholderInProse(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"none.md": "# Title\n\nThe text MARKCODEBLOCK0X appears in prose.\n",
		"both.md": "# Title\n\nMARKCODEBLOCK0X and MARKMARKCODEBLOCK1X\n\n```go\nfmt.Println(1)\n```\n",
	})
	for _, name := range []string{"none.md", "both.md"} {
		d, err := loadAt(filepath.Join(dir, name), 80, false)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if all := strings.Join(d.Plain, "\n"); !strings.Contains(all, "MARKCODEBLOCK0X") {
			t.Errorf("%s: the prose was replaced:\n%s", name, all)
		}
	}
}
