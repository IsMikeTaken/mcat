# mcat

[![Build](https://github.com/IsMikeTaken/mcat/actions/workflows/build.yml/badge.svg?branch=main)](https://github.com/IsMikeTaken/mcat/actions/workflows/build.yml)
[![Release](https://img.shields.io/badge/release-v1.0.1-blue)](https://github.com/IsMikeTaken/mcat/releases/latest)
[![Go](https://img.shields.io/badge/go-1.27.5-00ADD8?logo=go&logoColor=white)](go.mod)
![Linux, macOS and Windows](https://img.shields.io/badge/runs_on-Linux_%7C_macOS_%7C_Windows-lightgrey)
[![License: MIT](https://img.shields.io/badge/license-MIT-yellow)](LICENSE)

**Read your files in the terminal, as they were meant to look.**

mcat opens a file or a whole folder and shows it in a clear layout. Markdown gets real headings, tables
and diagrams. Code gets colours. A CSV file becomes a table, and a log shows its errors in colour. You move
around with the arrow keys or the mouse, follow links from page to page, and never leave the terminal.

![mcat showing a folder: the file list and the headings on the left, the document on the right](docs/images/viewer.png)

## Why mcat?

- **One reader for many files.** Markdown, MDX, source code, JSON, YAML, CSV, logs, diffs, HTML, EPUB,
  Word documents, pictures and [more](docs/usage.md#what-mcat-opens).
- **Easy to find your way.** The files and headings are always beside the text. Search one file or the
  whole folder, set bookmarks, and go back to the place where you were.
- **It helps you write.** mcat finds broken links and Markdown mistakes. Press `e` to open your editor,
  and the page is up to date when you come back.
- **It looks the way you like.** Choose one of 31 themes, or make your own with a live preview.
- **Safe and private.** mcat does not use the network, and a file cannot send control codes to your
  terminal.

## Install

### Download it

1. Go to the [latest release](https://github.com/IsMikeTaken/mcat/releases/latest).
2. Download the file for your computer:

   | Your computer | File |
   |---------------|------|
   | Windows | `mcat_1.0.1_windows_amd64.zip` |
   | Windows on ARM | `mcat_1.0.1_windows_arm64.zip` |
   | Mac with an Apple chip (M1 or newer) | `mcat_1.0.1_macos_arm64.tar.gz` |
   | Mac with an Intel chip | `mcat_1.0.1_macos_amd64.tar.gz` |
   | Linux | `mcat_1.0.1_linux_amd64.tar.gz` |
   | Linux on ARM, such as a Raspberry Pi with a 64-bit system | `mcat_1.0.1_linux_arm64.tar.gz` |

3. Unpack it and run `mcat`. You do not need to install anything else.

[Getting started](docs/guides/getting-started.md) shows each step for Windows, macOS and Linux.

### Or build it with Go

If you have Go `1.27.5` or newer:

```sh
go install github.com/IsMikeTaken/mcat@latest
```

## Try it

Open the folder you are in, or one file:

```sh
mcat
mcat README.md
```

Then use these keys. Press `?` to see them all.

| Key | What it does |
|-----|--------------|
| `↑` `↓` | move through the files, or scroll the text |
| `1` `2` `3` | go to the files, the headings or the document |
| `/` | search in this file |
| `ctrl+s` | search in all files of the folder |
| `ctrl+p` | open a file by a part of its name |
| `o` | show all links in this file |
| `backspace` | go back to the previous file |
| `t` | choose a theme |
| `q` | quit |

## Examples

### Read what another program prints

Send any output to mcat. It sees by itself that this is a diff, and colours it:

```sh
git diff | mcat
```

### Print a file and stop

`mcat render` prints a file the way mcat shows it. That is useful in scripts, and for a quick look at a
table:

```console
$ mcat render fruit.csv
   fruit       │ price │ stock
   ────────────┼───────┼──────
 1 apple       │ 0.40  │ 120
 2 pear, green │ 0.55  │ 64
```

### See a diagram without a browser

A Mermaid diagram in your Markdown is drawn as text:

````markdown
```mermaid
graph LR
Write --> Review
Review --> Publish
```
````

```text
┌─────┐     ┌──────┐     ┌───────┐
│Write├────►│Review├────►│Publish│
└─────┘     └──────┘     └───────┘
```

### Check your documentation

Open a Markdown file and press `L`. mcat lists every problem, such as a link to a file that does not
exist. Press `enter` to jump to it, or `e` to fix it in your editor.

![A list of the problems that mcat found in a file](docs/images/lint.png)

### Make it your own

```sh
mcat --config --global
```

Change colours, keys and layout on the left, and see the result on the right. Without `--global`, the
settings are only for the folder you are in.

![The settings on the left, with a live preview on the right](docs/images/settings.png)

## More pictures

| Search | Themes | A light theme |
|--------|--------|---------------|
| ![Search results marked in the document](docs/images/find.png) | ![The theme list with a small preview](docs/images/themes.png) | ![mcat with a light theme](docs/images/light.png) |

## Documentation

| Page | Read it to |
|------|------------|
| [Getting started](docs/guides/getting-started.md) | install mcat and open your first file |
| [Usage](docs/usage.md) | learn every screen, key and command |
| [Configuration](docs/configuration.md) | change themes, keys and layout |
| [Development](docs/development.md) | build, test and change mcat |
| [Changelog](CHANGELOG.md) | see what is new |

## Help and contributing

Did you find a problem, or do you miss something? [Open an issue](https://github.com/IsMikeTaken/mcat/issues/new/choose).
If you want to change the code yourself, start with [CONTRIBUTING](.github/CONTRIBUTING.md). Please report
security problems [in private](.github/SECURITY.md).

mcat is written in Go. It is built on [Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Glamour](https://github.com/charmbracelet/glamour), [Chroma](https://github.com/alecthomas/chroma) and
[mermaid-ascii](https://github.com/AlexanderGrooff/mermaid-ascii). Thank you to everyone who works on them.

## Licence

mcat is free to use, change and share under the [MIT licence](LICENSE).
