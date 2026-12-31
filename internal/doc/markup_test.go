package doc

import (
	"strings"
	"testing"
)

// conversions are inputs in another markup and the markdown they become.
type conversions []struct{ name, src, want string }

func (cs conversions) check(t *testing.T, format string) {
	t.Helper()
	for _, c := range cs {
		got, err := markupMarkdown(c.src, format)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		} else if got = strings.TrimSpace(got); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestHTMLToMarkdown(t *testing.T) {
	conversions{
		{"only the article", "<nav>menu</nav><main><h2>Title</h2><p>text</p></main><footer>foot</footer>", "## Title\n\ntext"},
		{"marks", "<p><b>bold</b> <em>slanted</em> <s>gone</s> <i> </i></p>", "**bold** *slanted* ~~gone~~"},
		{"text that looks like markdown", "<p>*not* [a](link) # &lt;b&gt;</p>", `\*not\* \[a\](link) \# &lt;b&gt;`},
		{"code", "<p><code>a  b</code> <code>`</code><code></code></p>", "`a b` `` ` ``"},
		{"code block", `<pre><code class="hl language-go">x := 1
</code></pre>`, "```go\nx := 1\n```"},
		{"code block with a fence", "<pre>```\nx\n```</pre>", "````\n```\nx\n```\n````"},
		{"lists", `<ul><li>one<ul><li>inside</li></ul></li><li><p>two</p></li></ul><ol start="3"><li>three</li><li>four</li></ol>`,
			"- one\n  - inside\n- two\n\n3. three\n4. four"},
		{"links", `<a href="b c.md">go</a> <a href="javascript:alert(1)">run</a> <a>none</a> <a href="x"></a>`, "[go](b%20c.md) run none"},
		{"pictures", `<img src="a.png" alt="A map"><img src="b.png">`, "![A map](a.png)"},
		{"quote, line break and rule", "<blockquote><p>a</p><p>b</p></blockquote>x<br>y<hr>", "> a\n> \n> b\n\nx\\\ny\n\n---"},
		{"table", "<table><thead><tr><th>a</th><th>b</th></tr></thead><tbody><tr><td>1 | 2</td></tr></tbody></table>",
			"| a | b |\n| --- | --- |\n| 1 \\| 2 |  |"},
		{"nothing from scripts and styles", "<p>a</p><script>x()</script><style>p{}</style><!-- note --><svg><text>s</text></svg>", "a"},
		{"empty table", "<table></table>", ""},
	}.check(t, FormatHTML)
}

func TestAsciiDocToMarkdown(t *testing.T) {
	conversions{
		{"headings and attributes", "= Top\n:toc: left\n// a comment\n\n== Part\n", "# Top\n\n## Part"},
		{"lists", "* one\n** inside\n. first\n. second\n- dash", "- one\n   - inside\n1. first\n1. second\n- dash"},
		{"source block", "[source,go,linenums]\n----\nx := 1\n\n* y\n----\n\nafter", "````go\nx := 1\n\n* y\n````\n\nafter"},
		{"literal block that never ends", "....\nx", "````\nx\n````"},
		{"note", "WARNING: Hot *surface*", "> [!WARNING] Hot **surface**"},
		{"links and pictures", "See https://x.com[the site], link:a.adoc[] and image::p.png[A map]", "See [the site](https://x.com), a.adoc and ![A map](p.png)"},
		{"table, a row to a line", "|===\n|a |b\n|1 |2\n|===", "| a | b |\n| --- | --- |\n| 1 | 2 |"},
		{"table, a cell to a line", "|===\n|a |b\n\n|1\n|2\nnot a cell\n|===", "| a | b |\n| --- | --- |\n| 1 | 2 |"},
	}.check(t, FormatASCIIDoc)
}

func TestReStructuredTextToMarkdown(t *testing.T) {
	conversions{
		{"levels in the order they appear", "=====\nTitle\n=====\n\nPart\n----\n\nDetail\n~~~~~~\n\nPart two\n--------\n", "# Title\n\n## Part\n\n### Detail\n\n## Part two"},
		{"links and literals", "Read `the guide <a.rst>`_ and run ``x --y``.", "Read [the guide](a.rst) and run `x --y`."},
		{"code block with options", ".. code-block:: go\n   :linenos:\n\n   x := 1\n     y\n\nafter", "```go\nx := 1\n  y\n```\n\nafter"},
		{"literal block", "Like this::\n\n    a\n      b\n\nafter", "Like this:\n\n```\na\n  b\n```\n\nafter"},
		{"note", ".. note:: Careful\n   with this.", "> [!NOTE] Careful with this."},
		{"note below its name", ".. warning::\n\n   One\n   two", "> [!WARNING] One\n> two"},
		{"picture", ".. image:: a b.png\n   :alt: x", "![image](a%20b.png)"},
		{"comment and unknown directive", ".. a comment\n\n.. topic:: T\n\n   body ``x``", "body `x`"},
		{"numbered list", "#. one\n#. two", "1. one\n1. two"},
	}.check(t, FormatRST)
}

func TestShowTags(t *testing.T) {
	for src, want := range map[string]string{
		"a <B x={1} /> c":        "a `<B x={1} />` c",
		"<Note>":                 "`<Note>`  ",
		"`<B />` and <b>":        "`<B />` and <b>",
		"```\n<B />\n```\n<C />": "```\n<B />\n```\n`<C />`  ",
	} {
		if got := showTags(src); got != want {
			t.Errorf("%q: got %q, want %q", src, got, want)
		}
	}
}
