# Performance

Rendering a file is the one expensive thing mark does. Everything you do while reading (scrolling,
drawing, finding) works with lines that are already rendered. These rules keep rendering out of your
way:

- **Rendering never blocks the screen.** Files render in the background. Until a file is ready, the
  current one stays on screen and keeps responding to keys.
- **Long files render in parallel.** Markdown of 16 KB or more is split into up to 4 pieces between
  top-level blocks, rendered at once, and joined, with output identical to one render.
- **Each render is done once.** The last 8 renders are cached, so going back, revisiting a file and
  leaving the theme picker with `esc` cost nothing. Mermaid drawings are cached separately.
- **Likely next files render ahead of time.** Resting on a file in the files pane, or picking a link,
  renders that file into the cache.
- **Theme steps and resizes don't wait for the document.** The panes redraw at once, and the document
  is rendered once, 150 ms after the last step or resize.
- **Markdown over 2 MiB is shown as plain text,** which opens in milliseconds. `R` renders it anyway.
- **Binary files are refused** after reading their first 1 KB.

This page lists what each action costs, measured by the app's benchmarks in `perf_test.go` and each
package's own (`internal/doc`, `internal/theme`, …), and why the
limits are where they are. The numbers are for mark (`v1/`). mark2 has the same benchmarks and lands
within a few percent of these; [Variants](variants.md) compares the two.

The frame numbers here (`View`, `Scroll`, `Navigate`, `ThemeStep`, `Resize`) were measured before the
benchmarks forced a true-colour profile, so Lip Gloss v1 had dropped the colour codes from the UI:
on a colour terminal a frame costs about 0.3–0.4 ms rather than 0.2 ms.

## Results

Medians of five runs (`-count 5`, about two minutes of continuous load) on an Intel Core i9-12900H
(20 threads), Linux, Go 1.27.2, on battery with the machine otherwise idle, drawing a 140×40
terminal. The stress file is 1,065 lines (100 KB) with 12 mermaid diagrams.

| Action | Benchmark | Time | Memory | Allocations |
|--------|-----------|-----:|-------:|------------:|
| Start `mark testdata` to the first frame | `Startup` | 4.1 ms | 0.66 MB | 10.7k |
| Render a short page (39 lines) | `Open/small` | 2.9 ms | 1.0 MB | 17.6k |
| Render a page with 5 mermaid diagrams | `Open/diagrams` | 9.3 ms | 7.8 MB | 58k |
| Render the stress file for the first time | `Open/stress` | 67 ms (42 ms in short runs) | 43 MB | 789k |
| Render it again after a theme step or resize | `Open/stress-warm` | 59 ms | 34 MB | 714k |
| Open a 2.6 MB file as plain text | `Open/over-limit` | 34 ms | 35 MB | 22.5k |
| Glamour on the stress file, one piece | `Glamour/single` | 76 ms (57 ms in short runs) | 24 MB | 682k |
| Glamour on the stress file, split in 4 | `Glamour/split` | 45 ms (29 ms in short runs) | 28 MB | 682k |
| Go back to a cached file | `Navigate/back` | 0.26 ms | 186 KB | 426 |
| Preview a theme and leave the picker with `esc` | `Navigate/picker-esc` | 0.36 ms | 215 KB | 1.6k |
| Draw one frame | `View/plain` | 0.21 ms | 177 KB | 289 |
| Draw one frame with every `e` highlighted | `View/find` | 0.30 ms | 235 KB | 646 |
| One scroll keypress, including the redraw | `Scroll` | 0.22 ms | 180 KB | 309 |
| One typed character in find (searching the stress file) | `Find` | 0.07 ms | 1.5 KB | 5 |
| Lint the stress file | `Lint` | 2.1 ms | 0.76 MB | 4.9k |
| One step in the theme picker, stress file open | `ThemeStep` | 0.49 ms | 306 KB | 1.3k |
| One resize event, stress file open | `Resize` | 0.37 ms | 214 KB | 844 |
| Load `config.example.yaml` | `Config` | 0.20 ms | 103 KB | 1.3k |

The `Open` rows run in the background in the app, so they are how long until the page appears, not
how long the screen stops. The keyboard is never held up by them.

**Short runs and long runs differ for rendering.** On battery, this laptop can't hold its clock speed
under minutes of load on every core, and the parallel renders feel that most. Opening a file is a
short burst, so the short-run figures in brackets (three runs of 15 iterations each, on a cooled-down
machine) are closer to what you see. Everything that isn't a render is the same either way.

The median run of each, as printed:

```text
goos: linux
goarch: amd64
pkg: mark
cpu: 12th Gen Intel(R) Core(TM) i9-12900H
BenchmarkStartup-20                 320     4136974 ns/op    663176 B/op    10727 allocs/op
BenchmarkOpen/small-20              418     2899536 ns/op   1028609 B/op    17642 allocs/op
BenchmarkOpen/diagrams-20           128     9266540 ns/op   7836987 B/op    58020 allocs/op
BenchmarkOpen/stress-20              16    66509946 ns/op  42680247 B/op   789492 allocs/op
BenchmarkOpen/stress-warm-20         18    59391851 ns/op  33813854 B/op   714394 allocs/op
BenchmarkOpen/over-limit-20          30    34199436 ns/op  34662104 B/op    22540 allocs/op
BenchmarkGlamour/single-20           14    75534119 ns/op  24333625 B/op   681747 allocs/op
BenchmarkGlamour/split-20            26    44727942 ns/op  28437320 B/op   682370 allocs/op
BenchmarkView/plain-20             4917      212117 ns/op    177331 B/op      289 allocs/op
BenchmarkView/find-20              3865      302797 ns/op    234520 B/op      646 allocs/op
BenchmarkScroll-20                 5034      221114 ns/op    180094 B/op      309 allocs/op
BenchmarkFind-20                  17835       66980 ns/op      1488 B/op        5 allocs/op
BenchmarkLint-20                    556     2087357 ns/op    759144 B/op     4858 allocs/op
BenchmarkThemeStep-20              2336      485325 ns/op    305915 B/op     1323 allocs/op
BenchmarkResize-20                 3048      369738 ns/op    213663 B/op      844 allocs/op
BenchmarkNavigate/back-20          4336      257687 ns/op    185862 B/op      426 allocs/op
BenchmarkNavigate/picker-esc-20    3072      358003 ns/op    215431 B/op     1627 allocs/op
BenchmarkConfig-20                 5875      203349 ns/op    102683 B/op     1280 allocs/op
```

This laptop's speed swings by 30% or more with power state, background load and how long it has been
busy. Compare numbers from the same run, not across machines or sessions.

## Reading the numbers

A terminal at 60 frames per second has 16.7 ms per frame, and people notice a delay from about
100 ms.

- **Everything interactive fits in one frame.** Scrolling, drawing, find, theme steps, resizes and
  moving between cached files all take under 0.5 ms, even with the stress file open. A frame costs the
  same at any length of file, because `View` only slices the rows on screen.
- **Opening a normal page is instant.** Short pages and pages with a few diagrams render within a
  frame.
- **Large files pay once, in the background.** The stress file takes about 40 ms to appear the first
  time. The screen keeps responding meanwhile, and after that, going back to it costs 0.2 ms.

## Parallel markdown rendering

Glamour was most of a first render: 49–62 ms of the stress file's 70–80 ms, depending on the session,
and nothing else could shorten it. Rendering top-level blocks in parallel does
([how](architecture.md#parallel-markdown-rendering)). Measured in one process, alternating one piece
and split on every iteration, 30 iterations each, so both saw the same conditions:

| Stress file | One piece | Split in 4 | |
|-------------|----------:|-----------:|-|
| Glamour stage | 62 ms | **24 ms** | −62% |
| Whole first render (`doc.Load`) | 76 ms | **38 ms** | −50% |

Against the code from before any of this page's changes (synchronous, no caches, one piece),
alternating short benchmark runs: **75 ms → 43 ms** for the first render of the stress file (medians
of 6).

Splitting uses 4 cores and about 17% more memory during the render (28 MB against 24 MB). Files under
16 KB aren't split: below that, splitting costs more than it saves.

**The output doesn't change.** The split render is compared with one glamour render byte for byte:
every sample file in all 7 built-in styles at 4 widths (588 split renders), each of 247 single cut
points on its own, and reference links split from their definitions. The full rendered output of every
sample in 3 themes at 4 widths (312 cases) is also identical to the output from before splitting
existed, with the normal 16 KB threshold and with splitting forced on every file.

## Before and after the caches and background rendering

The version before caching and background rendering, and the version with them (before parallel
rendering), were benchmarked alternately, six runs each, in the same session. Medians:

| Action, stress file | Before | After | |
|---------------------|-------:|------:|-|
| Go back to the previous file (`backspace`) | 94 ms | 0.21 ms | served from the render cache |
| Preview a theme, then `esc` | 88 ms | 0.34 ms | served from the render cache, with no 150 ms wait |
| One typed character in find | 0.53 ms | 0.06 ms | lower-case copy of the text made once per render |
| `R` on a large file, time the UI is held up | the whole render | 15 µs | the render runs in the background |
| Render it for the first time (`Open/stress`) | 89 ms | 81 ms | 8% faster, before parallel rendering |
| Start-up to the first frame | 4.6 ms | 4.6 ms | unchanged |

Drawing the code boxes on other cores while Glamour runs saved almost nothing on its own: Glamour slowed
down by about as much as the boxes took (code boxes are 4–8 ms alone; Glamour plus boxes together took
58 ms against 57 ms one after the other). The 8% came from the cheaper line scan and the diagram cache.

## Theme steps and resizes

Each theme renders code boxes and markdown in its own colours, and each width wraps differently, so a
theme change or a resize needs the document rendered again.

An event updates what is cheap at once: styles, borders, pane sizes and the hint line. If the render
cache already holds the document for the new theme and width, it is shown in the same keypress.
Otherwise mark asks for a render in 150 ms. Every later event, and opening any file, replaces that
request, and a request that has been replaced is dropped when its timer fires. Only the last event of
a burst renders, in the background. Until then the document keeps its old lines, in the old colours
or cut to the new width. Mermaid drawings depend on neither theme nor width, so these re-renders reuse
them (`Open/stress-warm`).

| With the stress file open | Per event | After the last event |
|---------------------------|----------:|---------------------:|
| Theme step | 0.42 ms | one background render, or none if cached |
| Resize event | 0.29 ms | one background render, or none if cached |
| `esc` back to the theme you had | 0.34 ms | none: it is cached |

**Why 150 ms:** key repeat on most systems is 25–40 steps per second (25–40 ms apart), and a drag sends
resize events faster still. So 150 ms is several times the gap between events, and a burst counts as
one. It is also short enough that the document catches up as soon as you stop.

## Caches and background work

| | Holds | Size | Dropped when |
|-|-------|-----:|--------------|
| Render cache | rendered files, by path, modification time, size, width, theme and the `R` choice | 8 files | least recently used; the file changes on disk; the config is reloaded |
| Mermaid cache | drawings, by a 64-bit FNV-1a hash of the source (the source is stored too, so a collision can't show the wrong drawing) | 256 drawings | least recently used |

A cached render of the stress file keeps about 4 MB; a 3 MB file rendered with `R` keeps about 60 MB.
So the cache holds tens of MB in normal use, and a few hundred MB at most if every entry is a large
forced render.

At most **two renders run at once**. Opening another file cancels the render you were waiting for:
if it hasn't started it never does, and if it is running it stops after its current stage. Glamour
can't be interrupted mid-render, so a cancelled render of a big file can hold its slot for up to a
second or two; the bound stops rapid navigation from piling renders up. A cancelled render that
finishes anyway still goes into the cache, since `backspace` may want it.

**Prefetching** starts 250 ms after the cursor stops on a file in the files pane, or on a link picked
with `[` / `]` or in the `o` list. It only runs when nothing else is rendering, never waits for a
slot, and opening the file while its prefetch runs takes that render over. It doesn't follow mouse
hovering: mark only receives mouse motion while a button is held.

If a render takes longer than **100 ms**, the status line says `rendering <file>…` until it lands.

## Large files

How rendering cost grows, measured once each on files made by repeating the stress file:

| File | Size | Render | Memory used while rendering | Memory kept | Lint |
|------|-----:|-------:|----------------------------:|------------:|-----:|
| stress ×1 | 0.1 MB | 83 ms | 38 MB | 4 MB | 2 ms |
| stress ×3 | 0.3 MB | 220 ms | 111 MB | 8 MB | 5 ms |
| stress ×10 | 1.0 MB | 0.75 s | 377 MB | 21 MB | 14 ms |
| stress ×30 | 3.1 MB | 2.4 s | 1.1 GB | 59 MB | 67 ms |

Cost grows steadily with size: about 0.75 s and 360 MB of short-lived memory per MB of markdown.

**The render limit is 2 MiB.** Markdown files larger than that open as plain text, wrapped but not
rendered, and the status line says `plain text mode: over the 2 MiB render limit · R renders it`.
Opening a 2.6 MB file that way takes 29 ms instead of about 2 s. Find, lint and the editor still
work. Headings and links need the rendered page, so the contents pane is empty and links can't be
followed. `R` renders the file in the background while you keep reading, and mark remembers that
choice for the rest of the session, through resizes and theme changes. `R` can be rebound as `render`
in the [config](configuration.md#key-bindings).

**Why 2 MiB:** rendering 2 MiB takes about 1.5 s and 750 MB of short-lived memory. Now that rendering
doesn't freeze the screen, the wait matters less, but the memory doesn't: a render that size briefly
uses most of a gigabyte. Most hand-written markdown is far smaller (the 1,065-line stress file is
100 KB), so plain text is the better default above 2 MiB, and one key gets the rendered page.

There is no upper limit on plain text. A file is read into memory whole, so a file of hundreds of MB
needs that much memory.

## Binary files

A file whose first 1 KB holds a NUL byte is treated as binary and refused with
`<name>: binary file, not text`. Text in UTF-8 never contains NUL; binary formats almost always do
near the start. git checks the first 8 KB the same way, and `http.DetectContentType` the first
512 bytes. Only the first 1 KB is read before refusing, so a large binary file costs nothing.

- Started on a binary file, `mark` exits with a message. In a directory it starts on the first file
  that isn't binary. Binary files stay in the tree and show the message when opened.
- Before this check, a 2 MB file of random bytes named `.md` took 2.8 s and 854 MB to "render".
- Text saved as UTF-16 has NUL bytes too, so it is refused; save it as UTF-8.

## Where rendering time goes

A CPU profile of `Open/stress` (an empty mermaid cache each time), as shares of all CPU time spent on
every core. The render keeps about 3.7 cores busy for its duration:

| Step | Share of CPU time |
|------|------------------:|
| Glamour rendering the markdown, in 4 pieces at once | about 53% |
| Code boxes: chroma highlighting and mermaid-ascii drawing, alongside Glamour | about 19% |
| Garbage collection | about 10% |
| Stripping styles into the plain-text copy | about 3% |
| Parsing (mark's own parse plus the one for the pieces) | about 3% |
| Joining boxes into the page, indexing headings and links | about 2% |

CPU time isn't wall time: the pieces and the code boxes run side by side, so the reader waits for the
slowest Glamour piece, not the sum. Running many goroutines at once costs some speed per core (shared
clock budget and memory traffic), which is why 4 pieces give about 2–2.5×, not 4×.

Inside Glamour, most of the time goes to its indent, padding and margin writers, which handle text
one character at a time, re-parsing escape codes as they go, and to formatting colour codes. That is
library code. mermaid-ascii also compiles its regular expressions for every diagram, which the mermaid
cache sidesteps on re-renders.

## Running the benchmarks

Run these in `v1/` or `v2/`; both have the same benchmarks.

```bash
go test -p 1 -run x -bench . -benchmem ./...              # everything, one package at a time
go test -run x -bench . -benchmem ./internal/doc/         # one module: rendering and lint
go test -run x -bench 'View|Scroll' -benchmem .           # the app's frames
go test -p 1 -run x -bench . -benchmem -count 5 ./... > new.txt
```

`-run x` skips the tests. Keep `-p 1` when benchmarking more than one package: otherwise `go test`
runs the packages' benchmarks at the same time and they slow each other down by up to three times. To compare two versions, save each run with `-count 5` or more and compare
them with [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat) (`benchstat old.txt new.txt`).
Run both in the same conditions, ideally alternating, on an idle machine. To alternate, build both
versions' test binaries (`go test -c -o old.test`) and run them in turns from their package folders;
[the audit](audit.md#performance) did this.

To see where time goes in one benchmark:

```bash
go test -run x -bench 'Open/stress' -cpuprofile cpu.out -o mark.test
go tool pprof -top -cum mark.test cpu.out
```

## The benchmarks

| Benchmark | Package | Measures |
|-----------|---------|----------|
| `Startup` | `main` | `discover`, `newModel`, rendering the first file and drawing the first frame, with an empty mermaid cache |
| `Open/small`, `Open/diagrams`, `Open/stress` | `internal/doc` | `Load` at 100 columns for three files from `testdata/`, with an empty mermaid cache |
| `Open/stress-warm` | `internal/doc` | the same with the stress file's diagrams cached, as after a theme step or resize |
| `Open/over-limit` | `internal/doc` | `Load` on the stress file repeated 25 times (2.6 MB, written to a temp folder), shown as plain text |
| `Open/txt` | `internal/doc` | `Load` on `testdata/reference/notes.txt`, a plain-text file |
| `Glamour/single`, `Glamour/split` | `internal/doc` | only the markdown stage of the stress file: one glamour render, and the same split into pieces (`renderChunked`) |
| `Stages/*` | `internal/doc` | each stage of rendering the stress file on its own: parse, lift, draw (diagrams cached), drop, index, find |
| `Tables` | `internal/doc` | laying out the stress file's tables (mark2 only) |
| `Lint` | `internal/doc` | `Lint` on the stress file |
| `Navigate/back` | `main` | following a link and pressing `backspace`, both served from the render cache, plus `View` |
| `Navigate/picker-esc` | `main` | `t`, `↓`, `esc` in the theme picker and any re-render `esc` asks for, plus `View` |
| `View/plain`, `View/find` | `main` | one `View` of the stress file, without and with find highlights |
| `Scroll` | `main` | `Update` with `j` plus `View`, wrapping back to the top at the end |
| `Find` | `main` | `search` for `the` in the stress file |
| `ThemeStep` | `main` | `↓` in the theme picker plus `View`, with the stress file open; the deferred render is not included |
| `Resize` | `main` | a `tea.WindowSizeMsg` alternating 120 and 140 columns plus `View`; the deferred render is not included |
| `Paint` | `main` | splicing three highlights into one styled row |
| `Config` | `internal/config` | `config.Load` on `config.example.yaml` |
| `NewStyles`, `ColorOf` | `internal/theme` | compiling a theme; reading one `hsl()` colour |
| `Save` | `internal/history` | saving a place into a full history file |
| `Cache/hit`, `Cache/put-evict` | `internal/lru` | the cache on a hit, and on a miss that evicts |

The numbers above are from one machine. Re-run the benchmarks and update this page when a change
moves them.
