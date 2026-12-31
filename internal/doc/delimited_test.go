package doc

import (
	"reflect"
	"strings"
	"testing"
)

func TestTableFiles(t *testing.T) {
	off := func(o *Opts) { o.NoHeader = true }
	for _, c := range []struct {
		name, file, body string
		change           func(*Opts)
		want             []string // the rows from the top
	}{
		{"commas", "a.csv", "name,qty\ntea,2\ncoffee,10\n", nil, []string{" name   │ qty", " ───────┼────", " tea    │ 2  ", " coffee │ 10 "}},
		{"semicolons", "a.csv", "a;b\n1,5;2\n", nil, []string{" a   │ b", " ────┼──", " 1,5 │ 2"}},
		{"tabs in a .csv", "a.csv", "a\tb\n1\t2\n", nil, []string{" a │ b", " ──┼──", " 1 │ 2"}},
		{"four spaces are not a tab", "a.tsv", "a\tb\nx    y\t2\n", nil, []string{" a      │ b", " ───────┼──", " x    y │ 2"}},
		{"quotes, a line break and a short row", "a.csv", "a,b\r\n\"1,\n2\"\r\n", nil, []string{" a    │ b", " ─────┼──", " 1,⏎2 │  "}},
		{"no header", "a.csv", "1,2\n3,4\n", off, []string{" 1 │ 2", " 3 │ 4"}},
		{"another separator", "a.csv", "a:b\n1:2\n", func(o *Opts) { o.Delimiter = ':' }, []string{" a │ b", " ──┼──", " 1 │ 2"}},
		{"numbers", "a.csv", "a\nx\ny\n", func(o *Opts) { o.Numbers = true }, []string{"   a", "   ─", " 1 x", " 2 y"}},
		{"a filter keeps the row numbers", "a.csv", "a\nx\ny\n", func(o *Opts) { o.Numbers, o.Filter = true, "Y" }, []string{"   a", "   ─", " 2 y"}},
		{"byte order mark", "a.csv", "\ufeff\"a\",b\n", nil, []string{" a │ b", " ──┼──"}},
	} {
		o := optsNow(80, false)
		if c.change != nil {
			c.change(&o)
		}
		if got := loadString(t, c.file, c.body, o).Plain; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestLongCellsAndRecords(t *testing.T) {
	long := strings.Repeat("x", 60)
	d := loadString(t, "a.csv", "name,,note\n"+long+",\"a\nb\",c,extra\n", optsNow(40, false))
	if d.Wide == 0 || !strings.Contains(d.Plain[2], "x…") {
		t.Errorf("a long cell isn't cut on screen: wide %d, %q", d.Wide, d.Plain[2])
	}
	if got, want := d.Record(2), "name: "+long+"\ncolumn 2: a\n  b\nnote: c\ncolumn 4: extra\n"; got != want {
		t.Errorf("record:\n got %q\nwant %q", got, want)
	}
	if got := d.Record(99); got != "" {
		t.Errorf("a row that isn't there: %q", got)
	}
	if d := loadString(t, "a.csv", "", optsNow(40, false)); len(d.Records) != 0 || !d.Empty {
		t.Errorf("empty file: %d records, empty %v", len(d.Records), d.Empty)
	}
}
