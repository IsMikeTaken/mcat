# Architecture

mark is a Go program built on [Bubble Tea](https://github.com/charmbracelet/bubbletea): a
`package main` that holds the UI, over five internal packages that know nothing about it. Only
`main` imports Bubble Tea, so rendering, configuration and the rest can be tested and benchmarked
on their own, without a model or a terminal.

There are two variants, each a full copy of that tree: `v1/` (mark) and `v2/` (mark2). This page
describes v1; [mark2](#mark2) at the end lists what v2 does differently, and
[Variants](variants.md) compares them.

## Packages

```mermaid
graph LR
  history --> config
  history --> doc
  config --> keys
  config --> theme
  doc --> theme
  doc --> lru
```

`main` imports all six. Imports only run one way, as drawn: nothing imports `main`, and only `main`
imports Bubble Tea.

| Package | File | What's in it |
|---------|------|--------------|
| `main` | `main.go` | arguments, finding files (`discover`), starting the program |
| | `ui.go` | the Bubble Tea model: state, layout, keys, mouse, drawing, overlays; the `styles` global |
| | `load.go` | opening files: the render cache, background render jobs, prefetching |
| | `configmsg.go` | the messages that reload and save the config off the UI loop |
| | `tree.go` | the folder tree in the files pane |
| | `list.go` | the sidebar lists (a `bubbles/list` behind a small adapter), pane frames and scrollbars |
| | `help.go`, `helptext.go` | the `?` screen and `--help` |
| | `scaffold.go` | `mark --config`: a starter config file |
| | `editor.go` | handing the file to your editor |
| | `browser.go` | opening web and mail links in the browser |
| `internal/doc` | `doc.go` | loading and rendering a file (`Load`); finding headings, links and matches in it |
| | `render.go` | rendering long markdown in parallel pieces with the same output as one glamour render |
| | `codebox.go` | code block boxes, syntax highlighting and mermaid drawing |
| | `lint.go` | the lint rules (`Lint`) |
| `internal/theme` | `theme.go` | palettes, themes and the styles compiled from them (`NewStyles`, `SGR`) |
| | `themes.go`, `hsl.go` | the built-in theme library and the colour arithmetic it is made with |
| `internal/config` | `config.go`, `configfile.go` | loading the config files, resolving custom themes, writing settings back |
| `internal/keys` | `keys.go` | key bindings and rebinding from the config |
| `internal/history` | `history.go` | where each opened folder was left |
| `internal/lru` | `cache.go` | a small thread-safe LRU cache, used for rendered files and mermaid drawings |

Each package's `*_test.go` files test it directly, and its `bench_test.go` (or `*_test.go`) holds its
benchmarks. The tests in `main` drive the model like a user. `testdata/` holds the sample docs the
tests open; see [Development](development.md#sample-docs).

## Start-up

```mermaid
graph TD
  Args[os.Args] --> Stat{file or directory}
  Stat -->|directory| Discover[discover]
  Stat -->|file| Single[single file]
  Discover --> Model[newModel]
  Single --> Model
  Config[config.Load] --> Model
  Model --> Program[tea.Program]
```

1. `main` reads the one argument (default `.`). A directory goes through `discover`, which walks it,
   keeps `.md`, `.markdown` and `.txt` files, skips hidden folders, `node_modules` and `vendor`, and
   sorts top-level files first. `main` starts on the first file that `checkText` doesn't find binary,
   and refuses a single binary file outright.
2. `config.Load(config.Files()...)` turns the config files into `config.Settings`. It never fails: problems come
   back as warnings, which `main` puts in the status line.
3. `newModel` builds the folder tree (only with two or more files) and applies the settings. The first
   file is kept in `model.pending` and opened on the first `tea.WindowSizeMsg`, because rendering needs
   the width. Until it has rendered, the screen says `rendering…` and only quit works.
4. The program runs on the alternate screen with mouse cell motion.

## From a file to lines

A document is rendered into a `doc.Doc`: styled lines plus everything the UI needs to find, click and
highlight in them. A `Doc` never changes after it is built, so the render cache can hand the same one
out again. Drawing a frame only slices its ready-made lines.

`doc.Load(ctx, path, opts)` depends only on its arguments. `doc.Opts` holds the width, the `R`
choice, the size limit, the colour profile and a copy of the theme's `Styles`, taken on the UI loop. The renderer never
reads the global `styles`, which the UI may change while a render runs in the background.

```mermaid
graph TD
  Read[readText and sanitise] --> Kind{markdown under the limit}
  Kind -->|txt or too big| Wrap[hard wrap]
  Kind -->|md| Parse[goldmark parse]
  Parse --> Lift[liftCodeBlocks]
  Lift --> Glamour[glamour render]
  Glamour --> Drop[dropBoxes]
  Drop --> Index[index headings and links]
```

`Load` in `internal/doc/doc.go`:

1. **Read.** `readText` reads the first 1 KB and refuses the file if it holds a NUL byte, the sign of a
   binary file, before reading the rest, and refuses a file over 16 MiB rather than read it whole.
`CheckText` does only the first part, for `main`.
2. **Sanitise.** `ESC` becomes `␛`, `CR` is dropped and tabs become four spaces, so file content can
   never send escape sequences to the terminal.
3. **Plain text.** A `.txt` file, or markdown over `RenderLimit` (2 MiB), is only hard-wrapped to the
   width; it has no headings or links. Over-limit markdown sets `Doc.Limited`, which the status line
   reports. `Opts.Full` skips the limit; the model sets it for files in `model.full`, the ones `R`
   was pressed on.
4. **Lift code blocks.** Glamour's code blocks wrap code and can't hold a mermaid drawing, so
   `liftCodeBlocks` (`codebox.go`) replaces every fenced block with a placeholder paragraph
   `MARKCODEBLOCK<n>X`. The tag grows (`MARKMARKCODEBLOCK…`) until the source doesn't contain it, so
   text in the document can never be taken for a placeholder. The placeholder keeps the fence's indent
   or quote marker, so it stays inside its list item or quote.
5. **Render, and draw the blocks alongside.** Glamour renders the rest with the theme's markdown style,
   word-wrapped to the width; long files in parallel pieces (see
   [Parallel markdown rendering](#parallel-markdown-rendering)). Meanwhile `drawAll` draws every block on a pool of goroutines, one per
   CPU: `codeBlock.draw` highlights code with chroma, or draws mermaid with mermaid-ascii (only
   `graph`, `flowchart`, `sequenceDiagram` and `erDiagram`, the types it draws correctly). Drawing
   doesn't depend on the width, so it needn't wait for glamour. Mermaid drawings are cached by an
   FNV-64a hash of their source (`drawings`, 256 entries; the source is stored too, so a hash collision
   can't show the wrong diagram). A drawing doesn't depend on the theme either, so re-renders after a
   theme step or resize skip mermaid-ascii. If mermaid-ascii panics on odd input, the diagram shows
   as source.
6. **Drop boxes in.** `dropBoxes` finds each placeholder line and swaps in the block's box, repeating
   whatever prefix glamour gave the line (indent, quote bar). Lines without the placeholder text are
   passed over with one substring check. `drawn.box` frames the drawing at the width that is left and
   truncates long lines rather than wrapping them.
7. **Index.** `Doc.index` walks the parsed source again and finds where each heading and link landed
   in the rendered lines, searching in document order so repeated words resolve to the right place.
   Links store a `Span` in terminal cells, so clicks and highlights line up with what is on screen.
   `wrappedHead` handles link text that glamour wrapped over two lines.

A `Doc` keeps `Lines` (styled), `Plain` (styles stripped) and `lower` (`Plain` lower-cased once, for
find). Selection and link lookups work on `Plain`, find on `lower`, and drawing uses `Lines`.

`ctx` is checked between stages, and the block-drawing pool skips the remaining blocks once it is
cancelled. Glamour itself can't be interrupted, so a cancelled render still finishes that stage
before returning `ctx.Err()`.

### Parallel markdown rendering

`renderMarkdown` (`render.go`) renders markdown of 16 KB or more in up to 4 pieces at once, with the
same bytes as one glamour render. It relies on how glamour builds its output: the document is a frame
(the style's `BlockPrefix`, the top-level blocks one after another, `BlockSuffix`), and each top-level
block's output depends only on the block and on whether it is the first in the document. A heading or
a paragraph that isn't first starts with a gap; nothing looks at the block that follows.

1. **Parse once.** The markdown is parsed with goldmark configured exactly as glamour configures it
   (`newMarkdown`). Link references are resolved during the parse, so a link and its definition can
   end up in different pieces.
2. **Cut between top-level blocks.** `pickCuts` cuts where the source passes each quarter of its
   length, at the next boundary where both neighbours are a paragraph, heading or blockquote. Code
   blocks are placeholder paragraphs by now. Lists, tables, HTML and definition lists never sit at a
   cut, and nothing is cut inside a block.
3. **Make each piece a document.** `piecesAt` moves the blocks into a new `ast.Document` per piece.
   Every piece after the first starts with a `spacer`: a node of mark's own kind that renders as
   nothing but makes the first real block "not first", so it gets the gap it has mid-document.
4. **Render in parallel.** Each piece renders on its own goroutine with its own goldmark renderer and
   glamour `ansi` renderer, built with the options `glamour.NewTermRenderer` uses.
5. **Join.** Each output's frame is stripped and the bodies are joined in order inside one frame.

It falls back to one glamour render when the file is short, the style isn't a built-in one, the
style's document has a `Prefix` or `Suffix` (which would repeat in every piece), there is no safe
cut, a piece fails or panics, or a piece's output doesn't sit inside the expected frame.
`TestChunkedRender` and `TestEveryCutPoint` compare it with glamour byte for byte.

`renderedLine` goes the other way, from a source line to a rendered one, for jumping to a lint
finding: it starts at the nearest heading above and looks for the line's first few words.

## The model

`model` in `ui.go` is the whole UI state: the tree and the two lists, the open `doc.Doc` and scroll
position, history for `backspace`, find state, the mouse selection, the picked link, and the
overlays (help, theme picker, lint list, link list).

### Update

`Update` handles these messages:

| Message | Comes from | Does |
|---------|------------|------|
| `tea.WindowSizeMsg` | the terminal | opens the pending file; marks the document stale when its width changed |
| `renderMsg` | the deferred render timer | renders the document again, if no newer request or open replaced it |
| `loadedMsg` | a background render | caches the result, and shows it if it is still the file wanted |
| `slowMsg` | a timer, `slowDelay` after a render starts | shows `rendering <file>…` in the status line |
| `prefetchMsg` | a timer, `prefetchDelay` after the cursor stops | prefetches the file under the cursor |
| `tea.KeyMsg` | the keyboard | `key` routes it (below) |
| `tea.MouseMsg` | the mouse | scroll, click, drag-select, follow links |
| `ConfigReloadedMsg` | `ctrl+r` | `reloadConfig` reads the file off the UI loop; `apply` switches to it |
| `FileModifiedMsg` | the editor exiting | reloads the file, or shows the editor's error |

Code that starts work while handling a message (a render job, a timer) appends a command to
`model.cmds`, and `Update` returns them all together.

### Deferred rendering

A theme change or a resize needs the document rendered again, which can take 100 ms or more. So
`setTheme` and the resize handler only set `model.stale`. After every message, `Update` turns a stale
flag into a request: it bumps `model.gen` and starts `rerender(gen)`, a `tea.Tick` that sends
`renderMsg{gen}` after `renderDelay` (150 ms). The handler renders only if `msg.gen` still equals
`model.gen`. Every later request bumps `gen`, and so does `open`, since an open renders for the
current theme and width. Older timers therefore fire and are dropped, and a burst of events ends in
one render. Until the render, `View` draws the old lines, which `pad` cuts to the new width. If the
render cache already holds the document for the new theme and width, `Update` skips the timer and
shows it at once; that is what makes `esc` in the theme picker instant.

### Opening files

`open` (`load.go`) is how every file reaches the screen: the first file, a click in the tree, a
followed link, `backspace`, a reload after a theme step, resize or edit, and `R`. It takes a `how`:
whether to push the current file onto the back history, whether to keep the scroll position, and a
function to run once the file shows (scroll to an anchor, set a message).

1. **Cache.** `keyFor` stats the file and builds a `docKey`: path, modification time, size, width,
   theme name, config generation, the `R` choice and the limit. Renders of an older version of the
   same file are dropped. On a hit in `model.cache` (an LRU of `docCacheSize`, 8, rendered files),
   `show` puts the file on screen in the same `Update`.
2. **Background job.** On a miss, `newJob` copies the render options on the UI loop and returns a
   `tea.Cmd` that Bubble Tea runs on its own goroutine. The job waits for one of two `renderSlots`,
   renders with `doc.Load`, and sends `loadedMsg`. The current file stays on screen meanwhile, and
   `slowMsg` adds `rendering <file>…` to the status line after 100 ms.
3. **Superseding.** The model waits for one job at a time (`model.fg`). A new `open` cancels the
   previous job's context and replaces it. A replaced job that has not started gives up its wait for a
   slot; one that is running stops at its next stage. A `loadedMsg` from a replaced job is still
   cached, since `backspace` may want it, but never shown.
4. **Showing.** `show` sets the document, rebuilds the contents list, marks the file in the tree, and
   runs the `how`. If the theme, width or file changed while the job ran, it marks the document stale
   so it is rendered again.

The two slots bound the renders running at once. Glamour can't be stopped mid-render, so a cancelled
render holds its slot until that stage ends; the bound keeps rapid navigation from piling renders up.

### Prefetching

After every message, `watchHover` looks at what the user points at without having opened it: the link
under the cursor in the link list, the link picked with `[` / `]`, or the file under the files-pane
cursor. When that changes, it starts a `prefetchDelay` (250 ms) timer. If the cursor is still there
when it fires, nothing else is rendering, and the file isn't cached, `prefetch` starts a job with no
`how` (`model.pf`), which only fills the cache. A prefetch never waits for a slot: if both are busy it
gives up. Opening the file while its prefetch still runs takes the job over instead of starting a
second render.

### Keys and contexts

`key` gives a key to the first of these that is open, so an overlay always owns the keyboard:
help, theme picker, lint list, link list, find box. Otherwise it tries the global keys, then the
focused pane (`listKey` for the two lists, `docKey` for the document).

The `context` (files, outline, doc, find, theme, help, lint, links) decides the status pill and the
hint line. `buildHints` pre-renders both for every context whenever the keys, theme or width change,
so `View` only picks one.

### Layout and drawing

`layout` returns three `rect`s. In split view, Files takes the top half of the sidebar and Contents
the bottom; the sidebar is at least `sidebar_width`, wide enough for the widest tree label, and at
most half the screen. With one file, or under 72 columns, the files and contents rects are empty and
the document takes the full width. The bottom two rows are the status and hint lines.

`View` builds each pane with `list.view` and `frame` (`list.go`), which draws the rounded border, the
title and a scrollbar on the right edge. The lists are `bubbles/list` models, paged, with `rowDelegate`
drawing each row; `Update` sizes them (`sizeLists`) and `view` draws a copy, so drawing changes nothing.
The lint and link overlays are `bubbles/table`s (`tableBox`, `tableLines`), a `bubbles/spinner` turns
while a render is awaited, and plain `.txt` files go through Glamour's renderer (`renderPlain`) with a
syntax tree mark builds itself, so nothing in them is read as markdown.

The document's scroll position is a `bubbles/viewport` (`m.vp`, read with `m.top()`, moved with
`scrollTo` or the viewport's own paging); it holds only the document's length, because the viewport
can't draw per-frame highlights. Document rows come from `docRow`, which collects highlights
for that line (selection, picked link, find matches) and hands them to `paint`. `paint` inserts
highlight escape codes into an already styled line in one pass; styling met inside a highlight is held
back and replayed after it, so the highlight stays readable and the rest of the line keeps its style.
Overlays are drawn last by `overlay`, which cuts a centred box into the body rows.

## Themes and styles

```mermaid
graph LR
  Palette --> Theme
  Theme --> NewStyles
  NewStyles --> Styles[styles global]
```

- A `Palette` is nine semantic colours. Empty means the terminal's own colour; `monochrome` leaves
  every one empty and relies on bold, faint and reverse.
- The built-in themes (`theme.Builtin`, `themes.go`) are `scheme`s: a neutral hue and saturation and three accent hues.
  `palette` takes each colour at a fixed HSL lightness step and moves it with `legible` (`hsl.go`) until
  it reaches its WCAG contrast target against the background the theme is made for.
- A `Theme` is a palette plus a glamour style name (`Markdown`) and a chroma style name (`Code`).
- `theme.NewStyles` compiles a theme into `Styles`. Most entries are `theme.SGR` values, a style compiled to its
  opening and closing escape codes, so drawing is plain string concatenation with no lipgloss calls.
- `styles` is a package-level variable in `main`. It is only replaced in `setTheme`, at start-up, on config
  reload and in the theme picker, never while drawing. Code boxes and markdown carry theme colours, so
  `setTheme` also marks the open document stale (see [deferred rendering](#deferred-rendering)).
  Background renders never read `styles`: each job copies it into its `doc.Opts` when it starts, and
  `internal/doc` can't see it at all.

Custom themes are read in `internal/config`: one YAML file per theme from the `themes` folder beside the
global config (`readThemes`), plus any under `themes:` in a config file (a file wins). They are resolved there too. `resolveTheme` builds a theme by first building the theme
it copies (recursively, with a `seen` list to catch loops), then laying the listed colours over the
copy with `decodeColors`. An invalid colour keeps the copied value and becomes a warning.

## Keys

`KeyMap` (`internal/keys`) groups the bindings the way the help shows them. `Actions` maps each config name
(`next_link`, `quit`, …) to its binding, and `Rebind` replaces the keys of the named actions while
keeping their descriptions. Mouse entries are built with `display`, a binding whose key can never be
typed, so they show in the help without matching key presses.

## Lint

`doc.Lint` (`internal/doc/lint.go`) does two passes over a markdown file:

1. **Lines.** Trailing spaces, tabs and blank runs, skipping lines inside fenced code. This pass also
   tracks fences to find one that is never closed.
2. **Syntax tree.** goldmark's AST for heading order, top-level headings, duplicate anchors, code
   block languages, image alt text and links. `offset` finds where a node starts in the source, and a
   binary search over line starts turns that into a line number.

`checkLink` resolves a local link with the same `resolve` the viewer uses, checks the file exists, and
for an anchor parses the target file to collect its heading slugs. Web links are not checked. Lint
runs on the UI loop when `L` is pressed: it takes about 2 ms on the 100 KB stress file (`BenchmarkLint`),
well under a frame, so it isn't worth a background job.

## Editor

`edit` (`editor.go`) builds the command with `editorCmd` and runs it through `tea.ExecProcess`, which
suspends the UI until the editor exits and then sends `FileModifiedMsg`. `fileArgs` knows how each
supported editor takes a line number.

## mark2

`v2/` is the same program on Bubble Tea v2, Lip Gloss v2, Bubbles v2 and Glamour v2 (`charm.land/...`).
Loading, caches, lint, config and keys are the same code. What changes:

- **Glamour v2.** Documents read the same, with two differences from mark: tables are sized
  slightly differently, and inline code is padded with no-break spaces so it wraps as a unit. In the
  plain text (find, copying, link and heading lookup) those are ordinary spaces, one cell wide either
  way. Parallel rendering works as in mark, with one more rule: Glamour v2 styles the padding of the
  line after a heading by what the heading left behind, so a piece never starts right after a heading
  (`canCut`). `TestChunkedRender` and `TestEveryCutPoint` hold it to Glamour v2's own output, byte for
  byte.

- **Drawing** (`look.go`, in `main`). Sections are set apart by spacing and one thin rule instead of boxes. Each
  pane is a `rect` with a header row and a padding (`pad`: 1 column in the sidebar, 2 around the
  document, 1 to 3 by terminal width); `rect.inner` is the content area under the header. The body is
  assembled row by row: the sidebar sections (`section`), the rule, then the document column. `boxed`
  draws the overlay frame and `tableBox` lays out the lint and link tables, with column widths taken
  from all rows so columns don't shift while scrolling.
- **Design tokens** (`internal/theme/tokens.go`). Everything mark2 draws comes from one `Tokens` set per theme: about
  forty colours by role (text levels, accents, borders, surfaces, headings, links, code, matches,
  states, status bar, a syntax palette). `NewStyles` (`theme.go`) is the only place styles are built;
  it groups them by where they show (`Pane`, `List`, `Doc`, `Table`, `Code`, `Status`, `Overlay`).
  The built-in themes (`themes.go`) are `scheme`s: a neutral hue and three accent hues, turned into
  tokens at fixed HSL lightness steps and nudged by `legible` (`hsl.go`) until each reaches its contrast
  target; `TestBuiltInContrast` checks them. Their markdown (`markdownStyle`) and code (`syntaxStyle`)
  are generated from the tokens too, so headings, inline code and syntax colours belong to the theme.
  A custom theme with changed `colors:` derives its tokens from its nine palette colours
  (`Palette.derive`). mark2 never paints the
  terminal's background, only surfaces: code blocks, inline code, the cursor row, matches.
- **Colour depth.** `tea.ColorProfileMsg` tells mark2 what the terminal shows. Code is highlighted in
  24-bit colour and Bubble Tea brings everything down to the terminal's profile. On 16 colours
  (`basic`) the styles drop surfaces, use reverse video for highlights and draw rules in the
  terminal's own colour, faint; the document is rendered again for it.
- **Code blocks and tables.** Fenced code and tables are lifted out of the markdown before glamour
  runs (`liftCodeBlocks`) and dropped back in as placeholders are found (`dropBoxes`). A code block is
  a rail, a label row and the code on its surface; a table (`internal/doc/table.go`) is a bold header, one rule
  broken at the gutters, columns apart by space and aligned as the source says, cells wrapped when the
  measure is narrow. For generated markdown, `typeset` rules each top-level heading and centres
  thematic breaks after rendering, in place, so line numbers don't move.
- **Focus.** The focused section's label has a `▌` marker and the accent colour; the focused list's
  cursor row has an accent rail on the selection colour, and an unfocused list keeps its cursor as a
  quiet row. The open file and the heading being read are in the accent colour. The marker is a
  character, so `monochrome` shows focus too.
- **Headers.** The sidebar sections are labelled files and contents; the document is headed by its
  path as a breadcrumb (`crumbs`). The status bar shows the mode, the heading being read, matches and
  a position meter; the key hints below it hide on terminals under 24 rows.
- **Breakpoints.** The sidebar is at least 24 wide, 28 from 120 columns and 32 from 160, and never
  leaves the document fewer than 48 columns. Files and contents share its height by how many rows
  each has, neither below 30%.
- **Reading width.** `docArea` caps the document's lines at `layout.max_width` (88 by default) and
  centres them in the pane. Rendering, the cache key and mouse hit-testing all use `docArea`, so they
  agree, and a capped render is cheaper on wide terminals.
- **Scrollbars.** The document's thumb runs in the last column of its pane; the sidebar's thumbs run
  in the rule, beside the section they belong to.
- **Overlays.** `overlay` dims the screen (styles removed, faint) and splices the box over its centre,
  so the box is the only thing that stands out.
- **Minimum size.** Below 40×10, `tooSmall` fills the screen with a note on the size mark2 needs.
- **Background detection.** `Init` asks the terminal for its background colour
  (`tea.RequestBackgroundColor`). The status bar is tinted only when the answer matches the theme:
  a dark theme on a dark terminal, a light one on a light terminal.
- **Bubble Tea v2 events.** `View` returns a `tea.View`, which also turns on the alternate screen and
  mouse reporting; keys arrive as `tea.KeyPressMsg` (space is `"space"`, so `bind` maps the config's
  `" "` to it); the mouse sends separate click, motion, release and wheel messages; copying uses
  `tea.SetClipboard`.
- **Lip Gloss v2 sizes.** `Width` and `Height` include the border and padding, so the code box body
  is rendered at `Width(w)` where v1 used `Width(w-2)`.

## Performance

Styles are compiled once per theme, and hint lines once per key, theme or size change. Files are
rendered in the background, once per file, width and theme, and then served from the cache. A frame
only slices ready-made lines and paints highlights, which takes about 0.2 ms on the long stress file.
[Performance](performance.md) has the measurements.
