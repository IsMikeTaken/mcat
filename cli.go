package main

import (
	"errors"
	"fmt"
	"strings"
)

// cliArgs is what was asked for on the command line.
type cliArgs struct {
	path   string
	config bool // --config: set up the config file instead of viewing
	global bool // --global: the global config rather than ./.mcat.yaml
}

var errHelp = errors.New("help")

// errVersion is -v or --version: print the version and stop.
var errVersion = errors.New("version")

// parseArgs reads `[--config [--global]] [path]`, flags before or after the path; `--` ends the flags.
func parseArgs(argv []string) (cliArgs, error) {
	a, seen, flags := cliArgs{path: "."}, false, true
	for _, s := range argv {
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
	return a, nil
}
