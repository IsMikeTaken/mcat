package main

import (
	"os"
	"regexp"
	"testing"
)

// TestVersionInSync: mark and mark2 are released together, so both main.go files carry the same version,
// in the form 1.0.0, 1.0.0-beta1 or 1.0.0-rc1.
func TestVersionInSync(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+(-(beta|rc)\d+)?$`).MatchString(version) {
		t.Errorf("version %q isn't 1.0.0, 1.0.0-betaN or 1.0.0-rcN", version)
	}
	b, err := os.ReadFile("../v1/main.go")
	if err != nil {
		t.Fatal(err)
	}
	other := ""
	if m := regexp.MustCompile(`var version = "([^"]+)"`).FindSubmatch(b); m != nil {
		other = string(m[1])
	}
	if other != version {
		t.Fatalf("v1/main.go has version %q, this module %q: bump both together", other, version)
	}
}
