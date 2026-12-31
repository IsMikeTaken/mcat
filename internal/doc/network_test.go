package doc

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Reading a document never loads what it points to: that would tell the picture's host who reads it.
func TestNothingIsFetched(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer server.Close()
	d := loadString(t, "a.md", "![a picture]("+server.URL+"/a.png)\n\n<img src=\""+server.URL+"/b.png\">\n\n| cell |\n|---|\n| ![c]("+server.URL+"/c.png) |\n", optsNow(100, false))
	if n := requests.Load(); n != 0 {
		t.Errorf("%d requests while reading a document", n)
	}
	if all := strings.Join(d.Plain, "\n"); !strings.Contains(all, "a picture") || !strings.Contains(all, "/a.png") {
		t.Errorf("the picture's text and address aren't shown:\n%s", all)
	}
}
