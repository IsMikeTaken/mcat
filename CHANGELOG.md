# Changelog

This file lists what changed in each version of mcat. It follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the version numbers follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.0.1] - 2026-12-31

The first stable version of mcat. (Version 1.0.0 was prepared, but never released.)

### Reading

- Markdown with headings, lists, tables, quotes and links. Code blocks have colours, and flowcharts,
  sequence diagrams and ER diagrams are drawn as text
- MDX, with the component tags shown as code
- Source code, JSON, YAML, TOML, INI, XML and `.env` files, with a list of their keys or parts
- CSV and TSV files as tables, logs and JSON lines with errors in colour, and diffs with line numbers
- HTML, AsciiDoc and reStructuredText as formatted text
- EPUB, Word and OpenDocument files, small previews of pictures, and the details of other binary files

### Finding your way

- A file list and a list of headings beside the document, with a preview as you move
- Search in the open file, in its code blocks, and in all files of a folder
- Quick open, open any path, bookmarks, and back and forward between files
- Follow links between files and to headings, or open web links in your browser
- Source view, go to a line, show only matching lines, and focus on one block, table or record
- Lint: a check for Markdown mistakes and broken links

### Making it yours

- 31 themes, and a settings screen with a live preview to make your own
- Settings for keys, layout and history, for every folder or for one
- Settings for single files, such as the format or the separator of a table

### On the command line

- `mcat render` prints a file and stops
- `command | mcat` reads what another program prints
- Downloads for Linux, macOS and Windows, for `amd64` and `arm64`

### Security

- Text in a file cannot send control codes to your terminal, also not when they are written as character
  references such as `&#27;`

## Before 1.0.1

The earlier versions, `1.0.0-beta` and `0.1.0`, were test versions made between October and December
2026. Their downloads are no longer available. The commit history shows how mcat was made.

[Unreleased]: https://github.com/IsMikeTaken/mcat/compare/v1.0.1...HEAD
[1.0.1]: https://github.com/IsMikeTaken/mcat/releases/tag/v1.0.1
