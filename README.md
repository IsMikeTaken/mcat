# mark

A terminal markdown viewer in a single binary. Browse a folder of docs, read them rendered, follow
links between files, search, lint, and jump into your editor, with the keyboard or the mouse.

```mermaid
graph LR
  Files[docs folder] --> mark
  mark --> Read[rendered pages]
  mark --> Lint[lint report]
  mark --> Editor[$EDITOR]
```

## Features

- **Rendered markdown:** headings, lists, tables, quotes and links, via [Glamour](https://github.com/charmbracelet/glamour).
- **Code blocks:** each one sits in a box labelled with its language and is syntax highlighted.
- **Mermaid diagrams:** flowcharts, sequence diagrams and ER diagrams are drawn as text. Other
  diagram types show their source, labelled with the type.
- **Folder tree** with collapsible folders, plus a contents pane for the open file.
- **Links:** step through a document's links, list them all, or click one; links to other files
  and headings open in mark, and `backspace` goes back. Web and mail links open in your browser.
- **Find** in the open file, with every match highlighted.
- **Lint:** check the open file for markdown problems and broken links, and jump to each one.
- **Edit:** open the file in `$VISUAL` / `$EDITOR`; it reloads when you quit the editor.
- **27 built-in themes**, made in HSL and checked for contrast (text at 12:1, accents at 7:1), a dark
  and a light version of each, switchable live; your own copies live one file each in
  `~/.config/mark/themes/`, and a theme the config names that no longer exists is offered for removal.
- **Your keys:** every key can be changed in the config file.
- **Plain text:** `.txt` files are drawn by Glamour with the theme, line for line, without markdown parsing.
- **Stays fast:** files render in the background and recent ones are cached, so every keypress
  answers in under a millisecond and going back is instant. Markdown over 2 MiB opens as plain text
  (`R` renders it), and binary files are refused ([details](docs/performance.md)).

## Two variants

mark comes in two builds of the same viewer, with the same keys, config file and documents:

| | mark (v1) | mark2 (v2) |
|-|-----------|------------|
| Look | compact and classic: rounded panes, faint borders off focus | modern and light: no boxes, a focus marker, the document at a readable width under its path, a status bar with the current heading and a position meter, overlays over a dimmed screen, tables for the lint and link lists |
| Built on | Bubble Tea v1, Lip Gloss v1, Glamour v1 | Bubble Tea v2, Lip Gloss v2, Glamour v2 |
| Speed | about 0.3 ms per frame | the same per frame (overlays up to 1.3×); end to end as fast or faster, partly thanks to its capped reading width |
| Terminal output | redraws changed lines | sends only changed cells: far fewer bytes, better over SSH |

[Variants](docs/variants.md) has the full comparison and how it was measured.

## Install

Needs Go 1.27 or newer.

```bash
go build -C v1 -o ../mark .     # the high-performance variant
go build -C v2 -o ../mark2 .    # the modern variant
install -m 755 mark mark2 ~/.local/bin/    # or anywhere on your PATH
```

## Quick start

```bash
mark                # browse the current directory
mark docs/          # browse a directory (subfolders included)
mark README.md      # open one file
```

Press `?` inside mark for every key, and `q` to quit. `mark2` takes the same arguments.

## Built with

| Package | What mark uses it for | mark (v1) | mark2 (v2) |
|---------|-----------------------|-----------|------------|
| [Bubble Tea](https://github.com/charmbracelet/bubbletea) | the terminal app: events, screen, mouse | v1.3.10 | v2.1.0 |
| [Lip Gloss](https://github.com/charmbracelet/lipgloss) | styles, borders and layout | v1.1 | v2.0.6 |
| [Bubbles](https://github.com/charmbracelet/bubbles) | the key bindings, help and find box | v1.0.0 | v2.2.1 |
| [Glamour](https://github.com/charmbracelet/glamour) | rendering markdown | v1.0.0 | v2.0.1 |
| [goldmark](https://github.com/yuin/goldmark) | parsing markdown for the outline, links, lint and parallel rendering | v1.7.13 | v1.7.13 |
| [Chroma](https://github.com/alecthomas/chroma) | syntax highlighting in code blocks | v2.20.0 | v2.20.0 |
| [mermaid-ascii](https://github.com/AlexanderGrooff/mermaid-ascii) | drawing mermaid diagrams as text | 2026-09 | 2026-09 |
| [x/ansi](https://github.com/charmbracelet/x/tree/main/ansi) | measuring and cutting styled text | v0.11.6 | v0.11.9 |
| [termenv](https://github.com/muesli/termenv) | terminal colour profiles and the clipboard | v0.16.0 | not used |
| [yaml.v3](https://github.com/go-yaml/yaml) | the config file | v3.0.1 | v3.0.1 |

mark2 imports the v2 Charm libraries from `charm.land/...`, which serves the same GitHub
repositories.

## Documentation

| Page | Covers |
|------|--------|
| [Usage](docs/usage.md) | panes, keys, mouse, links, find, lint, the editor, mermaid |
| [Configuration](docs/configuration.md) | the config file, themes, custom themes, key bindings, layout |
| [Architecture](docs/architecture.md) | how the code is laid out and how a file becomes a screen |
| [Development](docs/development.md) | building, tests, sample docs, and how to extend mark |
| [Performance](docs/performance.md) | benchmark results, what they mean, and how to run them |
| [Variants](docs/variants.md) | mark v1 against mark2: look, libraries, speed, and choosing one |

`mark docs` opens the documentation in mark itself.
