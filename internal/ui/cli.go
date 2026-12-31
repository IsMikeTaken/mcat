package ui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/IsMikeTaken/mcat/internal/doc"
)

// cliArgs is what was asked for on the command line.
type cliArgs struct {
	path   string
	config bool // --config: set up the config file instead of viewing
	global bool // --global: the global config rather than ./.mcat.yaml

	render bool   // mcat render: print the file instead of viewing it
	source bool   // --source: the file as written
	plain  bool   // --plain: without colours
	colour bool   // --color: colours even into a pipe
	width  int    // --width: cells per line
	as     string // --as: the format to read it as
}

var errHelp = errors.New("help")

// errVersion is -v or --version: print the version and stop.
var errVersion = errors.New("version")

// parseArgs reads `[--config [--global]] [path]` or `render [options] path`, flags before or after the path;
// `--` ends the flags. The path "-" is standard input.
func parseArgs(argv []string) (cliArgs, error) {
	a := cliArgs{path: "."}
	if len(argv) > 1 && argv[0] == "render" { // alone, "render" is a path
		a.render, argv = true, argv[1:]
	}
	seen, flags := false, true
	for i := 0; i < len(argv); i++ {
		switch s := argv[i]; {
		case flags && s == "--":
			flags = false
		case flags && strings.HasPrefix(s, "-") && s != "-":
			used, err := a.flag(s, argv[i+1:])
			if err != nil {
				return a, err
			}
			i += used
		case seen:
			return a, errors.New("one file or directory at a time")
		default:
			a.path, seen = s, true
		}
	}
	if a.global && !a.config {
		return a, errors.New("--global goes with --config")
	}
	if a.render && (a.config || !seen) {
		return a, errors.New("render needs a file, or - for standard input")
	}
	return a, nil
}

// flag sets one option. rest is what follows it; used is how many of those are its value.
func (a *cliArgs) flag(name string, rest []string) (used int, err error) {
	value := ""
	if len(rest) > 0 {
		value = rest[0]
	}
	switch name {
	case "--config", "-c":
		a.config = true
		return 0, nil
	case "--global", "-g":
		a.global = true
		return 0, nil
	case "--help", "-h":
		return 0, errHelp
	case "--version", "-v":
		return 0, errVersion
	case "--as":
		if !slices.Contains(doc.Formats, value) {
			return 0, fmt.Errorf("--as needs a format: %s", strings.Join(doc.Formats, ", "))
		}
		a.as = value
		return 1, nil
	}
	if a.render {
		switch name {
		case "--source":
			a.source = true
			return 0, nil
		case "--plain":
			a.plain = true
			return 0, nil
		case "--color":
			a.colour = true
			return 0, nil
		case "--width":
			if a.width, err = strconv.Atoi(value); err != nil || a.width < 20 {
				return 0, errors.New("--width needs a number, 20 or more")
			}
			return 1, nil
		}
	}
	return 0, fmt.Errorf("unknown option %s", name)
}
