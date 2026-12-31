package doc

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	glamourstyles "charm.land/glamour/v2/styles"
	"github.com/yuin/goldmark/text"

	"github.com/IsMikeTaken/mcat/internal/theme"
)

// testStyles is glamour's own styles plus one generated from tokens, which differs in heading spacing.
var testStyles = func() map[string]*ansi.StyleConfig {
	out := maps.Clone(glamourstyles.DefaultStyles)
	out["ember"] = theme.MarkdownStyle(emberTokens, false, false)
	out["ember-light"] = theme.MarkdownStyle(emberLightTokens, true, false)
	return out
}()

// glamourRender is the reference: one glamour render, as mcat did before splitting.
func glamourRender(t *testing.T, md, style string, width int) string {
	t.Helper()
	r, err := glamour.NewTermRenderer(glamour.WithStyles(*testStyles[style]), glamour.WithWordWrap(width), glamour.WithBaseURL(noBaseURL))
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Render(md)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// liftedSamples is every markdown sample as loadDoc hands it to glamour: code blocks lifted out.
func liftedSamples(t *testing.T) map[string]string {
	out := map[string]string{}
	for _, f := range discoverIn(t, "../../testdata") {
		if !IsMarkdown(f) {
			continue
		}
		b, err := readText(f)
		if err != nil {
			t.Fatal(err)
		}
		src := []byte(strings.NewReplacer("\x1b", "␛", "\r", "", "\t", "    ").Replace(string(b)))
		md, _, _ := liftCodeBlocks(mdParser.Parse(text.NewReader(src)), src)
		out[filepath.Base(f)] = md
	}
	return out
}

// firstDiff describes where two renders part, for a readable failure.
func firstDiff(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(al), len(bl)) {
		if al[i] != bl[i] {
			return fmt.Sprintf("line %d:\n  want %q\n  got  %q", i, al[i], bl[i])
		}
	}
	return fmt.Sprintf("line counts %d vs %d", len(al), len(bl))
}

// Splitting into pieces gives the same bytes as one glamour render, for every sample, style and width.
func TestChunkedRender(t *testing.T) {
	split := 0
	exhaustive := os.Getenv("MCAT_EXHAUSTIVE_RENDER_TESTS") == "1"
	for name, md := range liftedSamples(t) {
		if !exhaustive && name != "stress-long.md" {
			continue
		}
		for style := range testStyles {
			if !exhaustive && style != "dark" && style != "ember" {
				continue
			}
			for _, w := range []int{30, 100} {
				want := glamourRender(t, md, style, w)
				got, ok := renderChunked([]byte(md), testStyles[style], w, 4)
				if !ok {
					continue // nowhere safe to cut: one piece, the reference itself
				}
				split++
				if got != want {
					t.Errorf("%s, %s, width %d: %s", name, style, w, firstDiff(want, got))
				}
			}
		}
	}
	t.Logf("%d renders split", split)
	if split < 4 {
		t.Errorf("only %d renders were split; the test isn't exercising the splitting", split)
	}
}

// Every single cut point gives the same bytes: each kind of boundary (paragraph, heading, quote, code
// placeholder, in either order) is joined correctly on its own.
func TestEveryCutPoint(t *testing.T) {
	if os.Getenv("MCAT_EXHAUSTIVE_RENDER_TESTS") != "1" {
		t.Skip("enable with MCAT_EXHAUSTIVE_RENDER_TESTS=1")
	}
	cuts := 0
	for _, style := range []string{"dark", "ember"} {
		cfg := testStyles[style]
		for name, md := range liftedSamples(t) {
			src := []byte(md)
			step := 1
			if len(src) > chunkMin {
				step = 7 // the stress file has hundreds of boundaries
			}
			want := glamourRender(t, md, style, 80)
			n := len(topBlocks(newMarkdown().Parser().Parse(text.NewReader(src))))
			for i := 1; i < n; i += step {
				blocks := topBlocks(newMarkdown().Parser().Parse(text.NewReader(src))) // piecesAt moves nodes: parse afresh
				if !canCut(blocks, i) {
					continue
				}
				cuts++
				kinds := blocks[i-1].Kind().String() + "|" + blocks[i].Kind().String()
				got, ok := renderPieces(src, cfg, 80, piecesAt(blocks, []int{i}))
				if !ok || got != want {
					t.Errorf("%s, cut before block %d (%s): ok=%v %s", name, i, kinds, ok, firstDiff(want, got))
				}
			}
		}
	}
	t.Logf("%d cut points", cuts)
	if cuts < 100 {
		t.Errorf("only %d cut points tested", cuts)
	}
}

func TestChunkedRenderEdges(t *testing.T) {
	// reference links and their definitions in different pieces; a definition list; a quote; a list
	var b strings.Builder
	b.WriteString("# Title\n\nSee [the guide][guide] and [docs].\n\n")
	for i := range 40 {
		fmt.Fprintf(&b, "## Part %d\n\nParagraph %d with *emphasis*, `code` and a [ref link][guide].\n\n> quoted %d\n\n", i, i, i)
	}
	b.WriteString("- a list\n- that can't be cut\n\nTerm\n: definition\n\nLast with [docs].\n\n[guide]: https://example.com/guide\n[docs]: ./docs.md\n")
	md := b.String()
	for _, style := range []string{"dark", "light", "pink", "ascii", "ember"} {
		want := glamourRender(t, md, style, 70)
		got, ok := renderChunked([]byte(md), testStyles[style], 70, 4)
		if !ok || got != want {
			t.Errorf("%s: ok=%v %s", style, ok, firstDiff(want, got))
		}
		if strings.Contains(got, "[guide]") || strings.Contains(got, "][") {
			t.Errorf("%s: a reference link was not resolved", style)
		}
	}

	// nothing safe to cut: a single list or table
	list := strings.Repeat("- item\n", 3000)
	if _, ok := renderChunked([]byte(list), testStyles["dark"], 80, 4); ok {
		t.Error("a single list was split")
	}
	// renderMarkdown falls back to one glamour render, with the same result
	if got, err := renderMarkdown(list, testStyles["dark"], 80); err != nil || got != glamourRender(t, list, "dark", 80) {
		t.Errorf("fallback render differs: %v", err)
	}
	// short documents aren't split at all
	if got, _ := renderMarkdown("# Short\n\ntext\n", testStyles["dark"], 80); got != glamourRender(t, "# Short\n\ntext\n", "dark", 80) {
		t.Error("short render differs")
	}
}

// Every theme builds, plain and on a 16-colour terminal, and markdown in it renders.
func TestEveryThemeRenders(t *testing.T) {
	md := "# Title\n\nText with `code` and a [link](x.md).\n\n> quote\n\n---\n\n- [x] done\n"
	for name, th := range theme.Builtin {
		for _, basic := range []bool{false, true} {
			st := theme.NewStyles(th, true, basic)
			if st.Markdown == nil || st.Syntax == nil {
				t.Fatalf("%s: no markdown or code style", name)
			}
			if _, err := renderMarkdown(md, st.Markdown, 60); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

// A link shows its target as the file has it, so it can be read and copied.
func TestLinkTargets(t *testing.T) {
	d := loadString(t, "a.md", "[one](guide.md) [two](../up/b.md#part) ![three](img/c.png) [four](https://x.com/a)\n", optsNow(120, false))
	all := strings.Join(d.Plain, "\n")
	for _, want := range []string{"one guide.md", "two ../up/b.md#part", " img/c.png", "four https://x.com/a"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in:\n%s", want, all)
		}
	}
}
