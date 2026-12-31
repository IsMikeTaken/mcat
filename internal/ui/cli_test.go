package ui

import (
	"errors"
	"testing"
)

func TestParseArgs(t *testing.T) {
	for _, c := range []struct {
		argv []string
		want cliArgs
		err  bool
	}{
		{nil, cliArgs{path: "."}, false},
		{[]string{"docs"}, cliArgs{path: "docs"}, false},
		{[]string{"--config"}, cliArgs{path: ".", config: true}, false},
		{[]string{"-c", "-g"}, cliArgs{path: ".", config: true, global: true}, false},
		{[]string{"docs", "--config", "--global"}, cliArgs{path: "docs", config: true, global: true}, false},
		{[]string{"--", "-odd.md"}, cliArgs{path: "-odd.md"}, false},
		{[]string{"--global"}, cliArgs{}, true},
		{[]string{"--nope"}, cliArgs{}, true},
		{[]string{"a", "b"}, cliArgs{}, true},
	} {
		got, err := parseArgs(c.argv)
		if (err != nil) != c.err || (!c.err && got != c.want) {
			t.Errorf("%v: %+v %v", c.argv, got, err)
		}
	}
	for _, v := range []string{"-v", "--version"} {
		if _, err := parseArgs([]string{v}); !errors.Is(err, errVersion) {
			t.Errorf("%s: %v", v, err)
		}
	}
	if _, err := parseArgs([]string{"--help"}); !errors.Is(err, errHelp) {
		t.Errorf("--help: %v", err)
	}
}
