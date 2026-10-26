# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

mark is a terminal markdown viewer, built twice as two Go modules tied together by `go.work`:

- `v1/`: module `mark`, binary `mark`. Bubble Tea v1, Lip Gloss v1, Glamour v1, Bubbles v1 (`github.com/charmbracelet/...`).
- `v2/`: module `mark2`, binary `mark2`. Bubble Tea v2, Lip Gloss v2, Glamour v2, Bubbles v2 (`charm.land/.../v2`).

Never mix v1 and v2 Charm imports. Each variant is a full copy of one module: a `package main` (the UI,
the only package that imports Bubble Tea) over `internal/doc` (load, render, code boxes, lint, v2 tables),
`internal/theme` (themes, HSL, styles, v2 tokens), `internal/config`, `internal/keys`, `internal/history`
and `internal/lru`. Imports run history → config, doc; config → keys, theme; doc → theme, lru; main → all.
The two variants share no Go code. A fix or feature outside the drawing code (loading, caches, rendering, lint, config, keys) must be
made in **both** directories, with its tests. `diff -r v1 v2 --exclude=go.sum` shows the drift. Expected
differences are import paths, `look.go` (v2 only), the drawing half of `ui.go`, `list.go` frames, Bubble
Tea v2 event types, `max_width`, the heading jump (`#`, `{`/`}`, `ctxJump`; v2 only for now), live reload (`watchMsg`, `checkDisk`, `ReportFocus`; v2 only for now), copy code block and code find (`Doc.Blocks`, `rawCode`, `copy_block`, `copy_popup`, `c:`/`findCode`; v2 only for now), `w` width toggle, blur fade and `kept` (v2 only for now), design tokens / settings editor (`internal/theme/tokens.go`, `settings.go`,
`colorpick.go`, `draft.go`, `cli.go`, v2 only), `internal/doc/table.go` (v2 only), the Glamour v2 details in
`internal/doc/render.go` and `internal/doc/doc.go`, and `internal/theme/hsl.go`'s `rgbOf`/`RGBOf` (v1 reads hex
only) and `onColor` (v1 only).

## Commands

Go 1.27+. Run from the repo root:

```bash
go build -C v1 -o ../mark .          # mark
go build -C v2 -o ../mark2 .         # mark2
./mark testdata                      # sample docs built to break the renderer
go vet ./v1/... ./v2/...
go test -short ./v1/... ./v2/...     # both variants (~20 s each)
```

Inside `v1/` or `v2/`:

```bash
go test -run TestLint ./...                  # one test
go test -race ./...                          # after touching load.go, internal/lru or internal/doc (~2-3 min)
go test -run 'Chunked|EveryCut' ./...        # after upgrading glamour or goldmark
go test -run x -bench . -benchmem ./...      # benchmarks: app in main, modules in internal/* (docs/performance.md)
```

`python3 tools/compare.py ./mark ./mark2 <file>` compares both binaries end to end in a pty.

**Always rebuild the root binaries after changing code:** once the checks pass, run both `go build`
lines above, so `./mark` and `./mark2` in the repo root are always the newest code. Build into the root
only (never `v1/mark`, `v2/mark2` or `/tmp`), and rebuild both when a change touches both variants.

**Bump the beta version automatically:** `var version` in `v1/main.go` and `v2/main.go` goes up by
one beta (`1.0.0-beta1` → `1.0.0-beta2`) with every finished change that
alters what a binary does (feature, fix, behaviour or UI change), once per request, before the root
rebuild. Docs-, test- or comment-only changes don't bump it. Both files always carry the same version,
even when only one variant changed. Moving past beta (`1.0.0-rc1`, `1.0.0`) is the user's call. `TestVersionInSync` fails when the two differ.

## Architecture (big picture)

Full detail: `docs/architecture.md` (v1, with a mark2 section) and `docs/variants.md`.

- **A file becomes an immutable `doc.Doc`** (`internal/doc/doc.go` `Load`): read and sanitise (ESC → `␛`, binary
  and files over 16 MiB refused), lift fenced code and tables out as `MARKCODEBLOCK<n>X` placeholders (`codebox.go`;
  the tag grows until the source doesn't contain it), render with Glamour,
  draw code/mermaid boxes in parallel and drop them back in (`dropBoxes`), then index headings and links in
  rendered line/cell coordinates. `Doc` holds `Lines` (styled), `Plain`, and `lower` (for find). A `Doc` never
  changes after it is built, so the cache can share it.
- **Parallel rendering** (`internal/doc/render.go`) splits long markdown at safe top-level block boundaries and must
  produce the same bytes as one Glamour render. `TestChunkedRender` / `TestEveryCutPoint` enforce this.
  Don't change it without running them.
- **Rendering never happens in `View` or on the UI loop** (`load.go`): `open` checks the LRU cache keyed by
  `docKey` (path, mtime, size, width, theme, config generation, `R`, limit, colour depth); on a miss a
  background job (bounded by `renderSlots`, cancellable) sends `loadedMsg`. `m.fg` is the job the user waits
  for and `m.pf` a prefetch. Only the newest job is shown.
- **Deferred re-render:** theme changes and resizes only set `m.stale`; `Update` turns that into a
  `renderMsg{gen}` tick (150 ms). Older `gen`s are dropped, so a burst of events costs one render.
- **Styles** (`internal/theme`): `theme.NewStyles` compiles a theme into `theme.SGR` on/off escape pairs held in
  main's global `styles`, replaced only on the UI loop. Render jobs copy `styles` into `doc.Opts` when they start;
  `internal/doc` can't see the global. In v2, every colour comes from a per-theme `Tokens` set (`tokens.go`), and
  generated themes derive their Glamour and Chroma styles from it.
- **Model** (`ui.go`): one `model`. `key` routes to the open overlay first (help, theme picker, lint, links,
  find), then global keys, then the focused pane. `uiContext` picks the status pill and the pre-built hint
  line (`buildHints`). Commands started mid-`Update` are appended to `m.cmds`. Highlights are spliced into
  styled lines by `paint` without breaking ANSI codes.
- **Bubbles components (both):** sidebar lists are `bubbles/list` (paged) behind the `list` adapter in
  `list.go` (`Update` sizes them via `sizeLists`; `view` draws a copy); the document's scroll position is a
  `bubbles/viewport` (`m.vp`, `m.top()`, `scrollTo`) while `docRow` still draws the rows; lint/link (and v2
  heading) overlays are `bubbles/table` (`tableLines`); a `bubbles/spinner` turns while a render is awaited.
  `.txt` goes through Glamour's renderer with a hand-built syntax tree (`renderPlain`). Hover comes from the
  pointer cell (`m.ptr`, all-motion mouse), derived in View.
- **v2 specifics:** `look.go` draws everything (no boxes, focus marker, reading width capped at `max_width`
  and centred via `docArea`, which rendering, the cache key and mouse hit-testing all share). Background
  colour comes from `tea.RequestBackgroundColor` and colour depth from `tea.ColorProfileMsg` (`basic()` =
  16 colours or fewer).

## Conventions and test gotchas

- Tests in `main` drive the model like a user: `send(m, msgs...)` then `settle(m)` runs pending renders to the end;
  `press` uses `send`. Use `m.Update` directly to keep a render pending. Files go in `t.TempDir()` via `write`.
  Tests and benchmarks of an internal package live in it, with their own `helpers_test.go` (`write`, `loadAt`
  in the default theme); they reach testdata as `../../../testdata`. A test that needs the model stays in main.
- Tests depend on `testdata/` contents (`TestDocsSmoke` ≥ 15 files, `TestTree` exact top-level listing,
  `TestLinkList`, `TestLintInUI`, `edge-cases/empty.md`, `edge-cases/stress-long.md`). Check them when
  editing `testdata/`.
- `TestDocsLintClean` lints `README.md`, `docs/` and `testdata/mermaid/`, so keep docs lint-clean.
- New key action: binding in `KeyMap` + default in `DefaultKeyMap`, config name in `Actions` (`internal/keys`), `FullHelp`
  (and `buildHints` if it belongs on the hint line), handle in `model.key`, add to `config.example.yaml`
  (`TestExampleConfig` loads it).
- New built-in theme: a `scheme` (neutral hue/saturation, three accent hues) in `schemes` in both
  `internal/theme/themes.go` (v1 also names its chroma styles); it comes as `name` and `name-light`. `TestBuiltInContrast`
  must pass in both. Also list it in `docs/configuration.md` and `config.example.yaml`.
- Config: `~/.config/mark/config.yaml`, then `./.mark.yaml` on top; both variants read the same files.
  Your own themes are one YAML file each in `themes/` beside the first config (`readThemes`, `ThemesDir`
  in `internal/config`; a file wins over `themes:` in a config). Colours may be `hsl()` (`theme.ColorOf`). Themes
  that can't be shown (`theme.name` missing, a custom theme copying a missing one) are `config.Settings.Orphans`;
  the viewers (`orphanBox`/`orphanKey`) and the v2 editor ask before `config.RemoveOrphans` (`config.Unset`).
