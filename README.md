# mcat

[![CI](https://github.com/IsMikeTaken/mcat/actions/workflows/ci.yml/badge.svg)](https://github.com/IsMikeTaken/mcat/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
![Coverage](https://img.shields.io/badge/coverage-78.4%25-brightgreen)
![Latest release](https://img.shields.io/badge/release-0.1.0-blue)

mcat is a reader for your terminal. It shows Markdown, source code, data, logs, documents and more in
a clear layout. You can move through a folder with the arrow keys, follow links between pages, search
all files, and open a file in your editor.

![mcat showing a folder: the file list and headings on the left, the document on the right](docs/images/viewer.png)

## Versions

| Version | What it is |
|---------|------------|
| `0.1.0` | The latest release. You can download it. |
| `0.2.0` | The current source code. It is not released yet. |

Run `mcat --version` to see which version you have. The [changelog](CHANGELOG.md) lists what changed.

## Features

- **Formatted Markdown:** headings, lists, tables, quotes and links.
- **MDX files:** mcat shows the Markdown and the component tags. It does not run JavaScript or React.
- **Code blocks** with a language label and colours. Press `y` to copy one.
- **Many file types:** source code, JSON, YAML and TOML with a list of keys, CSV tables, logs, diffs,
  HTML, AsciiDoc, reStructuredText, EPUB, Word and OpenDocument files, and picture previews.
- **Mermaid diagrams:** flowcharts, sequence diagrams and ER diagrams are drawn as text.
- **Search** in the open file or in the whole folder, with every match marked.
- **Open anything:** quick open by name, open any path, and bookmarks.
- **Print and pipe:** `mcat render file` prints it, and `command | mcat` reads the output.
- **Links:** follow them, list them all, and go back to where you were.
- **Lint:** a check that finds Markdown mistakes and broken links.
- **31 colour themes:** 15 pairs of dark and light themes, and one that uses your terminal's colours.
- **Your own settings:** change keys, layout and colours in a settings screen with a live preview, or
  how one file is shown.
- **Fast:** files load in the background, so the app keeps responding.

## Screenshots

| Search | Choose a theme |
|--------|----------------|
| ![Search results marked in the document](docs/images/find.png) | ![The theme list with a small preview](docs/images/themes.png) |

| Lint report | Settings screen |
|-------------|-----------------|
| ![A list of problems that lint found in a file](docs/images/lint.png) | ![Colour settings on the left, live preview on the right](docs/images/settings.png) |

| A light theme |
|---------------|
| ![mcat with a light theme](docs/images/light.png) |

## Install

### Download a release

Get the archive for your computer from
[GitHub Releases](https://github.com/IsMikeTaken/mcat/releases). There are builds for Linux and
Windows, for `amd64` and `arm64` processors. You do not need Go to run them.

There is no ready-made download for macOS. On macOS, build mcat from the source code.

### Build from source

You need Go `1.27.5` or newer. In a copy of this repository, run:

```sh
go install .
```

On Linux and macOS you can also use the install script. It puts mcat in `~/.local/bin`:

```sh
./install.sh
```

## Quick start

```sh
mcat                      # read the current folder
mcat docs/                # read a folder, including its subfolders
mcat README.md            # read one file
mcat internal/ui/sample/  # try the sample files
mcat render data.csv      # print a file and stop
git log -p | mcat         # read what a command prints
mcat --config             # change settings, with a live preview
```

Inside mcat, press `?` to see all keys and `q` to quit.

## The most important keys

| Key | What it does |
|-----|--------------|
| `1` `2` `3` | go to the file list, the headings or the document |
| `↑` `↓` | move or scroll |
| `/` | search in the file |
| `ctrl+p` / `ctrl+s` | open a file by name / search the folder |
| `s` / `S` | show the file as written / settings for this file |
| `o` | list the links in the file |
| `backspace` | go back |
| `L` | check the file for mistakes |
| `t` | choose a theme |
| `e` | open the file in your editor |

## Documentation

| Page | What you learn |
|------|----------------|
| [Getting started](docs/guides/getting-started.md) | install and first use |
| [Usage](docs/usage.md) | screens, keys, mouse, links, search and lint |
| [Configuration](docs/configuration.md) | settings, themes and keys |
| [Development](docs/development.md) | build, test and change mcat |
| [Architecture](docs/architecture.md) | how the code is organised |
| [Performance](docs/performance.md) | how fast mcat is |

## Built with

mcat is written in Go and uses these libraries:

| Library | Version | Used for |
|---------|---------|----------|
| [Bubble Tea](https://github.com/charmbracelet/bubbletea) | `v2.4.1` | the terminal app |
| [Bubbles](https://github.com/charmbracelet/bubbles) | `v2.2.2` | lists, tables and input fields |
| [Lip Gloss](https://github.com/charmbracelet/lipgloss) | `v2.1.1` | layout and colours |
| [Huh](https://github.com/charmbracelet/huh) | `v2.0.3` | forms in the settings screen |
| [Glamour](https://github.com/charmbracelet/glamour) | `v2.0.1` | Markdown |
| [Goldmark](https://github.com/yuin/goldmark) | `v1.8.7` | reading Markdown structure |
| [Chroma](https://github.com/alecthomas/chroma) | `v2.27.0` | colours in code |
| [mermaid-ascii](https://github.com/AlexanderGrooff/mermaid-ascii) | pinned commit | diagrams |
| [yaml](https://github.com/yaml/go-yaml) | `v3.0.6` | settings and YAML files |
| [x/net](https://pkg.go.dev/golang.org/x/net/html) | `v0.63.0` | reading HTML |
| [x/image](https://pkg.go.dev/golang.org/x/image/webp) | `v0.49.0` | WebP pictures |

## Contributing and licence

Read [CONTRIBUTING](.github/CONTRIBUTING.md) before you open a pull request. mcat uses the
[MIT licence](LICENSE).
