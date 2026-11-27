package history

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mark", "history", "history.json")
	if err := Save(path, "/docs", Place{File: "/docs/a.md", Heading: "B", Offset: 3}); err != nil {
		t.Fatal(err)
	}
	if p := Read(path)["/docs"]; p.File != "/docs/a.md" || p.Heading != "B" || p.Offset != 3 || p.Seen == 0 {
		t.Fatalf("round trip: %+v", p)
	}
	for i := range historyKeep + 5 {
		Save(path, fmt.Sprintf("/p%d", i), Place{})
	}
	if n := len(Read(path)); n != historyKeep {
		t.Errorf("history holds %d paths, want %d", n, historyKeep)
	}
	if removed, err := Forget(path); !removed || err != nil {
		t.Fatalf("forget: %v %v", removed, err)
	}
	if _, err := os.Stat(filepath.Dir(path)); err == nil {
		t.Error("the history folder is still there")
	}
	if removed, err := Forget(path); removed || err != nil {
		t.Errorf("forgetting a missing file: %v %v", removed, err)
	}
	write(t, filepath.Dir(path), map[string]string{"history.json": "{}", "notes.txt": "mine"})
	if removed, err := Forget(path); !removed || err != nil {
		t.Fatalf("forget: %v %v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "notes.txt")); err != nil {
		t.Error("a folder with other files in it should stay")
	}
}

// A history file holding null (or broken JSON) is an empty history, and saving over it works.
func TestHistoryNull(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	os.WriteFile(path, []byte("null"), 0o644)
	if err := Save(path, "/docs", Place{File: "/docs/a.md"}); err != nil {
		t.Fatal(err)
	}
	if p := Read(path)["/docs"]; p.File != "/docs/a.md" {
		t.Errorf("after null: %+v", p)
	}
}

// BenchmarkSave is quitting with history on and a full file: read it, record the place, write it back.
func BenchmarkSave(b *testing.B) {
	path := filepath.Join(b.TempDir(), "history.json")
	for i := range historyKeep {
		Save(path, fmt.Sprintf("/p%d", i), Place{})
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := Save(path, "/docs", Place{File: "/docs/a.md", Heading: "B"}); err != nil {
			b.Fatal(err)
		}
	}
}

func TestHistoryConcurrentProcesses(t *testing.T) {
	if path := os.Getenv("MCAT_TEST_HISTORY_FILE"); path != "" {
		gate := path + ".start"
		deadline := time.Now().Add(5 * time.Second)
		for {
			if _, err := os.Stat(gate); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for writer start")
			}
			time.Sleep(time.Millisecond)
		}
		id := os.Getenv("MCAT_TEST_HISTORY_WRITER")
		for i := range 5 {
			if err := Save(path, fmt.Sprintf("%s/%d", id, i), Place{File: id}); err != nil {
				t.Fatal(err)
			}
		}
		return
	}

	path := filepath.Join(t.TempDir(), "history.json")
	results := make(chan error, 12)
	for i := range cap(results) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHistoryConcurrentProcesses$")
		cmd.Env = append(os.Environ(), "MCAT_TEST_HISTORY_FILE="+path, fmt.Sprintf("MCAT_TEST_HISTORY_WRITER=%d", i))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { results <- cmd.Wait() }()
	}
	if err := os.WriteFile(path+".start", nil, 0600); err != nil {
		t.Fatal(err)
	}
	for range cap(results) {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if got, want := len(Read(path)), cap(results)*5; got != want {
		t.Fatalf("%d successful writes left %d entries", want, got)
	}
}

func TestForgetWithoutHistoryKeepsFreshConfigClean(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history", "history.json")
	if removed, err := Forget(path); removed || err != nil {
		t.Fatalf("forget with no history: removed %v, %v", removed, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("forget with no history left files: %v %v", files, err)
	}
}
