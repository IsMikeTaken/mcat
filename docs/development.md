# Development

## Build and run

```bash
go build -C v1 -o ../mark .    # mark, the high-performance variant
go build -C v2 -o ../mark2 .   # mark2, the modern variant
./mark testdata                # the sample docs, a test bed of tricky markdown
./mark2 docs                   # these docs, in the modern variant
```

The `mark` and `mark2` binaries are ignored by git.

## Project layout

```text
.
├── go.work                       ties the two modules together
├── v1/                           mark: Bubble Tea v1, Lip Gloss v1 (module mark)
│   ├── main.go, ui.go, load.go, ...  package main: the UI, the only package that imports Bubble Tea
│   ├── perf_test.go                  app benchmarks: startup, frames, navigation (see performance.md)
│   └── internal/
│       ├── doc/                      loading, rendering, code boxes, lint; render benchmarks
│       ├── theme/                    themes, HSL arithmetic, compiled styles
│       ├── config/                   config files: read, resolve themes, write back
│       ├── keys/                     key bindings and rebinding
│       ├── history/                  where each folder was left
│       └── lru/                      the LRU cache
├── v2/                           mark2: Bubble Tea v2, Lip Gloss v2 (module mark2)
│   ├── the same tree, ported to the v2 libraries
│   ├── look.go, settings.go, ...     the modern look and the settings editor
│   └── internal/doc/table.go         tables; internal/theme/tokens.go: design tokens
├── tools/compare.py              runs both binaries in a terminal and compares them
├── testdata/                     sample docs both variants' tests open
├── docs/                         this documentation
└── config.example.yaml           every config option with its default; both variants read it
```

[Architecture](architecture.md) describes each package and file, and [Variants](variants.md) what
differs in v2.

### Keeping the variants in step

The two variants are separate copies: v1 and v2 share no Go code, because they build on different
major versions of Bubble Tea and Lip Gloss. A fix or feature outside the drawing code (loading,
caches, rendering, lint, config, keys) has to be made in both directories, with its tests. Diff them
to see what differs:

```bash
diff -r v1 v2 --exclude=go.sum
```

Everything except import paths, `look.go`, the drawing half of `ui.go`, `list.go`'s frames, the
Bubble Tea v2 event types (keys, mouse, `View`), the `max_width` setting, and the Glamour v2 details in
`internal/doc/render.go` (no cut after a heading) and `internal/doc/doc.go` (no-break spaces) should
match. Both variants have the same packages; v2 adds `table.go` and `tokens.go` to them. `help.go`, the `?`
screen's sections, is the same in both apart from imports.

## Tests

Run these in `v1/` or `v2/`:

```bash
go test ./...                       # every package: unit, layout, lint and smoke tests
go test -run TestLint ./...         # one test
go test ./internal/doc/             # one package
go test -run x -bench . -benchmem ./...              # all benchmarks, see performance.md
go test -run x -bench . -benchmem ./internal/doc/    # one module's benchmarks
```

From the repository root, `go test ./v1/... ./v2/...` runs both.

| Package | File | Tests |
|---------|------|-------|
| `main` | `perf_test.go` | benchmarks for each action a user waits on in the app; results in [Performance](performance.md) |
| | `main_test.go` | `discover`, plus the shared helpers `write`, `press`, `send`, `settle`, `loadAt`, `discoverIn` and the `sample` document |
| | `load_test.go` | background rendering: `R` not blocking, stale jobs cancelled, prefetching, the screen before the first render, renders not reading global styles |
| | `cache_test.go` | the render cache: hits on back, `esc` and old widths; misses on edits, new widths and config reloads |
| | `ui_test.go` | the model driven like a user: navigation, layout at many sizes, mouse, find, overlays, pane jumps, `R`, deferred rendering, anchors in the stress file, and a smoke test over every sample doc |
| | `lintui_test.go`, `configui_test.go`, `historyui_test.go` | the lint overlay and that the README, `docs/` and the mermaid gallery stay lint-clean; config through the UI; history through the UI |
| | `tree_test.go`, `editor_test.go`, `browser_test.go`, `help_test.go` | the folder tree; editor choice and line arguments; which links may open and `$BROWSER`; the `?` screen |
| `internal/doc` | `render_test.go` | parallel markdown rendering against one glamour render, byte for byte: every sample in every built-in style at 4 widths, every single cut point, reference links split from their definitions, the fallbacks |
| | `doc_test.go` | heading and link indexing, wrapped links, `.txt` handling, `Resolve` and `Slug`, binary detection, the render and size limits, colour profiles, cancelling |
| | `codebox_test.go` | code boxes at several widths, inside lists and quotes; mermaid types; the mermaid drawing cache; parallel drawing matching sequential; prose that looks like a placeholder |
| | `lint_test.go` | every lint rule |
| | `bench_test.go` | rendering benchmarks: `Open`, `Glamour`, each stage, `Lint` |
| `internal/theme` | `theme_test.go` | every built-in theme names real styles and valid colours, and reads at its contrast targets |
| `internal/config` | `config_test.go`, `configfile_test.go` | config loading, warnings, custom themes, `config.example.yaml`; writing settings back, symlinked configs |
| `internal/keys`, `internal/lru`, `internal/history` | `*_test.go` | rebinding; the LRU; the history file, including a broken one |

Each internal package has its own small `helpers_test.go` (`write`, and in `doc` a `loadAt` that
renders in the default theme); `main_test.go` keeps the ones that drive the model.

Files render in background jobs, which tests run themselves rather than through Bubble Tea:
`send(m, msgs...)` delivers messages and then `settle(m)`, which runs the pending render to the end.
Use `m.Update` directly when a test needs a render to stay pending. `press` uses `send`. Run the
tests with `-race` after touching `load.go`, `internal/lru` or `internal/doc`:

```bash
go test -race ./...
```

`internal/doc/render.go` depends on how glamour builds its output (see
[Architecture](architecture.md#parallel-markdown-rendering)). After upgrading glamour or goldmark,
run `go test -run 'Chunked|EveryCut' ./...`: if glamour changed, these fail rather than mark showing
subtly different pages. The full `-race` run takes about a minute and a half, mostly these tests.

Tests that need a file write it into `t.TempDir()` with `write`. Tests that need a real tree of docs
use `testdata/`.

### Sample docs

`testdata/` is a small documentation site built to break the renderer: nested folders, cross-file
links and anchors, every mermaid diagram type, long lines, unicode, HTML, broken markdown, an empty
file, a `.txt` file, and `.markdown` / `.MD` extensions. Go tooling ignores folders named `testdata`,
so these files never become part of the build.

Several tests depend on its contents, so check them when you change it:

- `TestDocsSmoke` opens every file at three sizes and expects at least 15 files.
- `TestTree` expects the exact top-level listing.
- `TestLinkList` and `TestClickFollowsLink` expect the first links in `index.md`.
- `TestLintInUI` expects `edge-cases/broken.md` to end in an unclosed `python` fence and
  `guide/getting-started.md` to be lint-clean.
- `TestEmptyFile` and the benchmarks use `edge-cases/empty.md` and `edge-cases/stress-long.md`.

## Extending mark

### Add a built-in theme

Add a `scheme` (a neutral hue and saturation, and three accent hues) to `schemes` in
`internal/theme/themes.go`, in both variants; v1 also names its chroma styles. It comes as `name` and
`name-light`. `TestBuiltInThemesAreValid` checks the style names and colours, and
`TestBuiltInContrast` that every colour reads. Add the name to the theme lists in
[Configuration](configuration.md#themes) and `config.example.yaml`.

### Add a key action

1. Add the binding to a group in `KeyMap` and give it a default in `DefaultKeyMap` (`internal/keys`).
2. Add its config name to `Actions`, so it can be rebound.
3. Put it in `FullHelp` (and in a context's set in `buildHints` if it belongs on the hint line).
4. Handle it in `model.key`, or in the overlay's own key function.
5. Add it to `config.example.yaml`; `TestExampleConfig` checks the file still loads cleanly.

### Add a lint rule

Line-based rules go in the first loop of `Lint` (`internal/doc/lint.go`), which already skips fenced code. Rules about structure
go in the `ast.Walk` switch. Call `add(line, "rule-name", format, ...)`, then add the case to
`TestLint` and a row to the rule table in [Usage](usage.md#lint).

### Teach mark an editor's line flag

Add the editor's binary name to the right case in `fileArgs` in `editor.go` and a case to
`TestEditorLine`.

### Draw another mermaid type

mermaid-ascii reads unknown types as flowcharts and draws nonsense, so `drawable` in
`internal/doc/codebox.go` lists the types it handles. Add a type there only once mermaid-ascii
supports it, and check it against `testdata/mermaid/`.

## Keep docs lint-clean

`TestDocsLintClean` lints `README.md`, everything in `docs/` and `testdata/mermaid/`. Run
`./mark docs` and press `L` to see findings in place.
