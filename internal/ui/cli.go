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
	a, seen, flags := cliArgs{path: "."}, false, true
	if len(argv) > 1 && argv[0] == "render" { // alone, "render" is a path
		a.render, argv = true, argv[1:]
	}
	for i := 0; i < len(argv); i++ {
		s := argv[i]
		value := func() (string, error) {
			if i++; i < len(argv) {
				return argv[i], nil
			}
			return "", fmt.Errorf("%s needs a value", s)
		}
		switch {
		case flags && s == "--":
			flags = false
		case flags && (s == "--config" || s == "-c"):
			a.config = true
		case flags && (s == "--global" || s == "-g"):
			a.global = true
		case flags && (s == "-h" || s == "--help"):
			return a, errHelp
		case flags && (s == "-v" || s == "--version"):
			return a, errVersion
		case flags && a.render && s == "--source":
			a.source = true
		case flags && a.render && s == "--plain":
			a.plain = true
		case flags && a.render && s == "--color":
			a.colour = true
		case flags && a.render && s == "--width":
			v, err := value()
			if a.width, _ = strconv.Atoi(v); err != nil || a.width < 20 {
				return a, errors.New("--width needs a number, 20 or more")
			}
		case flags && s == "--as":
			v, err := value()
			if err != nil || !slices.Contains(doc.Formats, v) {
				return a, fmt.Errorf("--as needs a format: %s", strings.Join(doc.Formats, ", "))
			}
			a.as = v
		case flags && strings.HasPrefix(s, "-") && s != "-":
			return a, fmt.Errorf("unknown option %s", s)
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
