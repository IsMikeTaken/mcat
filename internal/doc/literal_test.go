package doc

import (
	"reflect"
	"strings"
	"testing"
)

const patch = `diff --git a/x.go b/x.go
index 1..2 100644
--- a/x.go
+++ b/x.go
@@ -10,3 +10,4 @@ func x()
 same
--- old
+++ new
+more
 end
diff --git a/gone b/gone
--- a/gone
+++ /dev/null
@@ -1 +0,0 @@
-bye
`

func TestDiffLines(t *testing.T) {
	lines := strings.Split(strings.TrimSpace(patch), "\n")
	got, outline := diffLines(lines)
	want := []diffLine{{'f', 0, 0}, {'f', 0, 0}, {'f', 0, 0}, {'f', 0, 0}, {'@', 0, 0},
		{' ', 10, 10}, {'-', 11, 0}, {'+', 0, 11}, {'+', 0, 12}, {' ', 12, 13},
		{'f', 0, 0}, {'f', 0, 0}, {'f', 0, 0}, {'@', 0, 0}, {'-', 1, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines:\n got %v\nwant %v", got, want)
	}
	if want := []entry{{3, 1, "x.go"}, {4, 2, "@@ -10,3 +10,4 @@ func x()"}, {12, 1, "gone"}, {13, 2, "@@ -1 +0,0 @@"}}; !reflect.DeepEqual(outline, want) {
		t.Errorf("outline:\n got %v\nwant %v", outline, want)
	}
}

// On a wide screen a diff has two columns: a removed line stands beside the one that replaces it.
func TestSideBySideDiff(t *testing.T) {
	d := loadString(t, "a.diff", patch, optsNow(sideBySide, false))
	row := func(text string) string {
		for _, l := range d.Plain {
			if strings.Contains(l, text) {
				return strings.Join(strings.Fields(l), " ")
			}
		}
		return ""
	}
	for text, want := range map[string]string{"-- old": "11 --- old │ 11 +++ new", "+more": "│ 12 +more", "same": "10 same │ 10 same", "-bye": "1 -bye │"} {
		if got := row(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
	for _, h := range d.Headings {
		if h.Title == "gone" && !strings.HasPrefix(d.Plain[h.Line], "+++ /dev/null") {
			t.Errorf("the heading %q is at %q", h.Title, d.Plain[h.Line])
		}
	}
	if narrow := loadString(t, "a.diff", patch, optsNow(sideBySide-1, false)); strings.Contains(strings.Join(narrow.Plain, "\n"), "│ 12 +more") {
		t.Error("two columns on a narrow screen")
	}
}

func TestSourceViewAndFilter(t *testing.T) {
	o := optsNow(80, false)
	o.Source = true
	if got := strings.Join(loadString(t, "a.html", "<p>x</p>\n", o).Plain, "\n"); !strings.Contains(got, "1 <p>x</p>") {
		t.Errorf("source view:\n%s", got)
	}
	o = optsNow(80, false)
	o.Filter = "b(" // not an expression, so plain text
	d := loadString(t, "a.go", "a()\nb()\nc()\n", o)
	if got := d.Plain; len(got) != 2 || !strings.Contains(got[0], "&b(  1/3") || !strings.Contains(got[1], "b()") {
		t.Errorf("filter: %q", got)
	}
}

func TestOutlines(t *testing.T) {
	for _, c := range []struct {
		name, body string
		want       []string
	}{
		{"a.go", "package p\n\ntype T struct{}\n\nfunc (t *T) M() {}\n\nfunc F() {}\n\nconst A = 1\n", []string{"type T", "func T.M", "func F"}},
		{"a.ini", "; c\nx=1\n[part]\ny: 2\n", []string{"x", "part", "y"}},
		{"a.toml", "a = \"\"\"\nb = 1\n\"\"\"\n[[t]]\nc = 1\n", []string{"a", "t", "c"}},
	} {
		var got []string
		for _, h := range loadString(t, c.name, c.body, optsNow(80, false)).Headings {
			got = append(got, h.Title)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
