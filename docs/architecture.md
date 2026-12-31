# Architecture

mcat is written in Go. It uses [Bubble Tea](https://github.com/charmbracelet/bubbletea), a library for
terminal apps. This page explains how the code is organised.

## Layers

The code has three layers. Each layer only uses the layers inside it. This idea comes from
"clean architecture": the core of the program does not depend on the user interface.

```mermaid
graph TD
  Main[main.go: start the program] --> UI[internal/ui: what you see and do]
  UI --> Core[internal packages: the core]
```

| Layer | Folder | Job |
|-------|--------|-----|
| Entry point | `main.go` | holds the version values and calls `ui.Run` |
| Presentation | `internal/ui` | command line, screens, keys, mouse and the settings editor |
| Core | `internal/doc`, `config`, `theme`, `keys`, `history`, `lru` | files, formatting, settings and storage |

Two rules keep this clean:

- Only `internal/ui` runs the terminal app. So the core can be tested without a terminal. (`theme` and
  `keys` use a few types from the Bubbles library, such as key bindings and table styles.)
- The core never imports `internal/ui`. Go's `internal` folder also stops other projects from using
  these packages.

### Core packages

```mermaid
graph LR
  history --> config
  history --> doc
  config --> keys
  config --> theme
  doc --> theme
  doc --> lru
```

| Package | What it does |
|---------|--------------|
| `internal/doc` | reads a file of any supported type, formats it, finds headings and links, and lints |
| `internal/config` | reads and saves settings files |
| `internal/theme` | colours and styles |
| `internal/keys` | key bindings |
| `internal/history` | remembers where you were |
| `internal/lru` | a small cache that drops the least used entry |

### Files in internal/ui

| File | What is in it |
|------|---------------|
| `run.go`, `cli.go`, `helptext.go` | the start: command line options, `--help`, finding the files, `mcat render` |
| `model.go`, `update.go` | the state of the viewer, and how it reacts to events |
| `keys.go`, `mouse.go` | what each key and click does |
| `load.go`, `document.go` | loading files in the background, the cache, and showing a loaded file |
| `reader.go`, `find.go`, `links.go`, `outline.go`, `copy.go`, `lint.go` | things you do in the open file |
| `tree.go`, `list.go` | the file list and the heading list |
| `chooser.go`, `filesettings.go`, `themepicker.go`, `themefilter.go`, `help.go` | lists and screens over the document |
| `layout.go`, `look.go`, `paint.go` | where everything goes, and drawing it |
| `settings*.go`, `colorpick.go`, `draft.go`, `confirm.go` | the settings screen |
| `configmsg.go`, `orphans.go` | reading and saving settings in the background, and themes that no longer exist |
| `editor.go`, `browser.go` | opening your editor or browser |
| `sample/` | sample files that are built into the program for the settings preview |

### File types in internal/doc

`format.go` decides the type of a file from its name. Every type ends up as the same `doc.Doc`.

| File | Types |
|------|-------|
| `doc.go`, `render.go`, `codebox.go`, `table.go` | Markdown |
| `literal.go` | code, data files, logs and diffs, shown line by line |
| `delimited.go` | CSV and TSV |
| `markup.go` | HTML, AsciiDoc, reStructuredText and MDX tags: turned into Markdown |
| `books.go` | EPUB, Word and OpenDocument: turned into Markdown |
| `media.go` | pictures and file details |
| `focus.go` | one block, table or record on its own |

Only Go's own packages and `golang.org/x` are used to read these types. mcat starts no other program
for them.

## Start of the program

1. `Run` reads the command line. The standard path is the current folder.
2. For a folder, it collects the files that mcat can show. It skips hidden folders and folders such as
   `node_modules`, `vendor` and `dist`. Files at the top level come first.
3. It loads the settings. A mistake in a file does not stop mcat. It becomes a warning on the screen.
4. It builds the model and starts Bubble Tea. The first file is loaded when the screen size is known.

## From a file to the screen

A file becomes a `doc.Doc`: the finished, coloured lines, plus the positions of headings, links and code
blocks. A `Doc` never changes after it is made. That is why it can safely be cached and used again.

```mermaid
graph TD
  Read[read the file] --> Convert[turn documents into Markdown]
  Convert --> Kind{Markdown and small enough}
  Kind -->|no| Plain[lines, table, picture or details]
  Kind -->|yes| Parse[read the Markdown structure]
  Parse --> Lift[take out code blocks and tables]
  Lift --> Render[format the text with Glamour]
  Render --> Back[put the blocks back]
  Back --> Index[find headings and links]
```

1. **Read.** A file over 16 MiB is refused. A binary file shows only its details.
2. **Clean.** Control codes are replaced, so a file cannot change your terminal. Tabs become spaces.
3. **Plain text and code.** `.txt` files are shown as written. Code, data and logs get colours and line
   numbers in one box. Their lines are not wrapped: you scroll sideways.
   Markdown over 2 MiB is only wrapped, unless you press `R`.
4. **Take out code blocks.** Glamour cannot keep code lines whole or draw diagrams. So mcat replaces
   each block with a marker, such as `MARKCODEBLOCK0X`. The marker is changed if the file already
   contains it.
5. **Format.** Glamour formats the text while other goroutines colour the code and draw diagrams. A
   goroutine is a small task that runs at the same time as others.
6. **Put back and index.** The boxes replace the markers. Then mcat records where each heading and link
   ended up.

### Parallel markdown rendering

Markdown of 16 KB or more is formatted in up to four parts at the same time. The result is exactly the
same as formatting it in one go.

- mcat cuts only between paragraphs, headings and quotes, never inside a block.
- Each part after the first starts with an invisible block, so spacing stays correct.
- If anything is unusual, mcat formats the whole file in one go.

The tests `TestChunkedRender` and `TestEveryCutPoint` compare both results byte for byte.

## The model

Bubble Tea works with a **model** (the state), an **update** step (react to an event) and a **view**
step (draw the screen). The model is in
`model.go`, the update step in `update.go`, and drawing starts in `look.go`.

### Messages

| Message | When | What happens |
|---------|------|--------------|
| `tea.WindowSizeMsg` | the screen size changes | open the first file, or format again |
| `renderMsg` | a short delay has passed | format again after a theme or size change |
| `loadedMsg` | a file is ready | cache it and show it if still wanted |
| `slowMsg` | loading takes long | show a progress message |
| `prefetchMsg` | the cursor rests on a file or link | load it early |
| `tea.KeyPressMsg`, `tea.MouseMsg` | you use keyboard or mouse | handle the action |
| `ConfigReloadedMsg` | `ctrl+r` | use the new settings |
| `FileModifiedMsg` | the editor closes | load the file again |

### Deferred rendering

After a theme or size change, mcat redraws the screen at once and waits 150 ms before it formats the
document again. Only the newest request is used. So holding a key or resizing a window causes only one
new format.

### Opening files

1. **Cache.** If mcat already formatted this file for this width and theme, it shows it at once. The
   cache keeps up to eight files, within about 32 MiB.
2. **Background job.** Otherwise a job formats the file. At most two jobs run at the same time.
3. **Newer requests win.** A new choice cancels the older job.
4. **Show.** The result is shown, and the file list and heading list are updated.

When your cursor rests for 250 ms on a file or link, mcat loads it early, but only when it is not busy.

## Drawing

- The screen is built from ready-made lines. Only highlights are added for each frame.
- Styles are prepared once for each theme.
- Width is measured with `theme.Width`, a fast version of the standard measure.
- Overlays, such as help, are drawn on top.
- On terminals with 16 colours, mcat uses simpler highlights.

## Themes

A theme is a set of named colours plus a style for Markdown and code. The built-in themes are
calculated from a few base colours. Each colour is adjusted until it is easy to read on its background,
and tests check this. Background jobs get their own copy of the styles, so a theme change cannot affect
a job that is running.

## Lint

Lint reads the file twice: once line by line, and once by its Markdown structure. It checks that linked
files and headings exist. It does not check web links. It runs in the background.

## Editor

mcat stops its screen, runs your editor, and continues when the editor closes.
