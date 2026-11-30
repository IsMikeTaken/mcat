# mcat

[![Go Reference](https://pkg.go.dev/badge/github.com/IsMikeTaken/mcat.svg)](https://pkg.go.dev/github.com/IsMikeTaken/mcat)
[![CI](https://github.com/IsMikeTaken/mcat/actions/workflows/ci.yml/badge.svg)](https://github.com/IsMikeTaken/mcat/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/IsMikeTaken/mcat)](https://goreportcard.com/report/github.com/IsMikeTaken/mcat)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
![Coverage](https://img.shields.io/badge/coverage-83.7%25-brightgreen)
![Version](https://img.shields.io/badge/version-1.0.0--beta9.9-blue)

A terminal reader for Markdown, MDX, plain text, and code files. Move through any folder with the arrow keys to
preview each file, follow links between pages, or jump into your editor.

Current version: `1.0.0-beta9.9` (`mcat --version`). See [pkg.go.dev](https://pkg.go.dev/github.com/IsMikeTaken/mcat)
and [Documentation](docs/README.md).

```mermaid
graph LR
  Files[docs folder] --> mcat
  mcat --> Read[rendered pages]
  mcat --> Lint[lint report]
  mcat --> Editor[$EDITOR]
```

## Features

- **Rendered markdown:** headings, lists, tables, quotes and links, via [Glamour](https://github.com/charmbracelet/glamour).
- **MDX reading.** Open `.mdx` files directly, browse them in a folder, or follow a link to one.
  mcat renders their Markdown statically. Running JavaScript expressions and React components requires an MDX runtime.
- **Code blocks:** each one sits in a box labelled with its language and is syntax highlighted.
- **Mermaid diagrams:** flowcharts, sequence diagrams and ER diagrams are drawn as text. Other
  diagram types show their source, labelled with the type.
- **Keyboard previews.** Press `1` to focus the file tree. Moving onto a file updates the reader and
  its heading list while focus stays in the tree. Press `2`, then `/` to filter Contents and preview
  matching headings. Press `#` to find a heading from a single-file view or a narrow terminal.
  Press `3` to scroll the document.
- **Links:** step through a document's links, list them all, or click one; links to other files
  and headings open in mcat, and `backspace` goes back. Web and mail links open in your browser.
- **Link inspector.** Press `o` to inspect destinations, `y` to copy the selected target, or `enter` to follow it.
- **Find** in the open file, with a pending indicator while searching and every match highlighted.
- **Lint:** check the open file for markdown problems and broken links, and jump to each one.
- **Edit:** open the file in `$VISUAL` / `$EDITOR`; it reloads when you quit the editor.
- **31 built-in themes.** Choose from 15 dark and light pairs plus monochrome. The colour themes
  are checked for contrast across body text, links, selections, and highlighted code. Keep your own
  themes in `~/.config/mcat/themes/`. Press `t` to preview colours on the open document. Wider pickers also show a
  sample of headings, links, selections, search and code. Press `/` to filter the current theme group.
- **Settings and theme editing.** Run `mcat --config` to adjust sidebar and reading widths, choose
  the starting pane, control copy notifications and history, and remap reader shortcuts. Create a
  custom theme with Markdown and syntax styles, palette colours, or individual design tokens.
  The sample document previews widths and theme changes. On short, narrow terminals, `v` switches
  between settings and preview. Press `ctrl+s` to save. [Configuration editor](docs/configuration.md#the-config-editor-mcat---config)
- **Plain text:** `.txt` files are drawn by Glamour with the theme, line for line, without markdown parsing.
- **Code files:** source and config files matched by [Chroma](https://github.com/alecthomas/chroma) are syntax-highlighted with the active theme, so `mcat` works in any directory—even ones without Markdown.
- **Stays fast:** files render in the background and recent ones are cached, so you can keep reading during a render. Markdown over 2 MiB opens as plain text
  (`R` renders it), and binary files are refused ([details](docs/performance.md)).

## Install

Install from a local checkout with Go (`1.27.4+`, no `make` required):

```sh
go install .
```

Or run the local installer (`~/.local/bin` on Linux/macOS):

```sh
./install.sh
```

Prebuilt archives for Linux, macOS, and Windows (`amd64` and `arm64`) are
published on [GitHub Releases](https://github.com/IsMikeTaken/mcat/releases).
The packaged executable does not require Go.

## Quick start

```bash
mcat                # browse the current directory
mcat docs/          # browse a directory (subfolders included)
mcat README.md      # open one file
mcat sample/        # try file previews, Contents, and links between formats
mcat --config       # edit settings and preview theme changes
```

Press `t` to preview themes. Try **Letterpress** for carmine headings and ink-blue links, or
**Tidepool** for sea-glass headings and coral links. Both have light variants.

Press `?` inside mcat for every key, and `q` to quit.

## Samples

| File | Try it in mcat |
|------|---------------|
| [Sample document](sample/guide.md) | Filter headings, follow a local link, find `render`, and copy a Go code block. |
| [MDX page](sample/overview.mdx) | Open Markdown prose alongside an MDX import and component, then follow a link back to the guide. |
| [Plain text](sample/record.txt) | Read Markdown-like punctuation and indentation as literal text. |
| [Mermaid diagrams](sample/notes.md) | Compare rendered sequence and ER diagrams with the source fallback for a pie chart. |

In `mcat --config`, press `enter` on a colour to try the sliders, or on **max width** to type a
reading width. Press `p` to preview a different colour depth and `o` to cycle preview overlays.
Press `esc` and choose **Discard** to leave without saving. See the [example YAML](config.example.yaml)
for the corresponding file format.

## Built with

- **TUI & rendering:** [Bubble Tea v2](https://charm.land/bubbletea/v2) (`v2.2.0`),
  [Bubbles v2](https://charm.land/bubbles/v2) (`v2.2.2`), [Huh v2](https://charm.land/huh/v2) (`v2.0.3`),
  [Lip Gloss v2](https://charm.land/lipgloss/v2) (`v2.1.1`), and [Glamour v2](https://charm.land/glamour/v2) (`v2.0.1`).
- **Parsing & diagrams:** [Goldmark](https://github.com/yuin/goldmark) (`v1.8.7`),
  [Chroma v2](https://github.com/alecthomas/chroma/v2) (`v2.27.0`),
  [mermaid-ascii](https://github.com/AlexanderGrooff/mermaid-ascii), and
  [yaml/v3](https://go.yaml.in/yaml/v3) (`v3.0.6`).

## Documentation

| Page | Covers |
|------|--------|
| [Usage](docs/usage.md) | panes, keys, mouse, links, find, lint, the editor, mermaid |
| [Getting Started](docs/guides/getting-started.md) | cross-platform install, run, and verification |
| [Configuration](docs/configuration.md) | the config file, themes, custom themes, key bindings, layout |
| [Architecture](docs/architecture.md) | how the code is laid out and how a file becomes a screen |
| [ADR 0001](docs/architecture/adr/0001-repository-structure.md) | repository structure and cross-platform decisions |
| [Development](docs/development.md) | building, tests, sample docs, and how to extend mcat |
| [Performance](docs/performance.md) | benchmark results, what they mean, and how to run them |

`mcat docs` opens the documentation in mcat itself.
