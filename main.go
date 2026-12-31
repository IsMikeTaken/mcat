// Command mcat is a terminal reader for Markdown, MDX, plain text and source code.
//
//	mcat                browse the current folder
//	mcat README.md      read one file
//	mcat --config       edit the settings, with a live preview
//
// This package only starts the program. The layers, from the outside in:
//
//	main.go       entry point and release values
//	internal/ui   command line, viewer and settings editor (presentation)
//	internal/*    rendering, lint, config, themes, history, keys and cache (core)
package main

import "github.com/IsMikeTaken/mcat/internal/ui"

// version, commit, and date are release metadata injected at build time via -ldflags.
var (
	version = "1.0.1"
	commit  = "none"
	date    = "unknown"
)

func main() { ui.Run(version, commit, date) }
