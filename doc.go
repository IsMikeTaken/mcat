/*
Command mcat is a terminal reader for Markdown, MDX, and plain text.

Browse a folder with the arrow keys to preview files, inspect headings and links,
find text in the open document, lint Markdown files, or jump into $EDITOR.

# Quickstart

Open the current directory, a specific file, or the interactive settings editor:

	mcat
	mcat README.md
	mcat --config

# Architecture

The root package owns the CLI entry point, Bubble Tea UI model, and embedded
sample documents. Shared rendering, lint rules, configuration, themes, history,
key bindings, and caching live under internal/.
*/
package main
