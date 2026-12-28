# Development

## Build and test

You need Go `1.27.5` or newer.

```sh
go build -o ./mcat .
./install.sh          # install to ~/.local/bin (or use --dir or --prefix)
go test ./...
go vet ./...
```

The automated checks on GitHub (`.github/workflows/ci.yml`) run:

- format check and `go vet`
- build of the program and `mcat --version`
- tests with the race detector and coverage
- golangci-lint and `govulncheck` (a check for known security problems)
- a GoReleaser check, and a test build for pull requests

A tag such as `v0.1.0` starts the release workflow.

## Project layout

```text
main.go            program start and version values
internal/ui/       command line, screens, settings editor, sample files
internal/doc/      reading, formatting and lint
internal/config/   settings files
internal/theme/    colours and styles
internal/keys/     key bindings
internal/history/  reading position
internal/lru/      cache
testdata/          files used by tests
tools/             release scripts and the tmux review tool
docs/              documentation
```

See [Architecture](architecture.md) for the reasons.

## Tests

Run these from the top folder:

```sh
go test ./...                                  # all tests
go test -run TestLint ./...                    # tests with this name
go test ./internal/doc/                        # one package
go test -run x -bench . -benchmem ./...        # all benchmarks
```

| Folder | What the tests cover |
|--------|----------------------|
| `internal/ui` | using the app as a person would: keys, mouse, layout, search, settings, history, benchmarks |
| `internal/doc` | formatting, links, code boxes, diagrams, lint |
| `internal/theme` | built-in themes are valid and easy to read; the fast width measure |
| `internal/config` | reading and saving settings |
| `internal/keys`, `lru`, `history` | key changes, the cache and saved positions |

The tests in `internal/ui` run from the top folder, so they can use `testdata/`, `docs/` and
`README.md`. Timers fire at once in these tests.

Helpers for interface tests: `send` delivers events and finishes background jobs, and `press` sends
keys. Use `m.Update` when a test needs a job to stay open.

After you change `load.go`, `internal/lru` or `internal/doc`, also run:

```sh
go test -race ./...
```

After you update Glamour or Goldmark, also run:

```sh
MCAT_EXHAUSTIVE_RENDER_TESTS=1 go test -run 'Chunked|EveryCut' ./internal/doc
```

Tests write new files into a temporary folder, not into the project.

### Sample docs

`testdata/` is a small documentation site made to challenge the program: nested folders, links, every
Mermaid type, long lines, special characters, broken Markdown and an empty file. Some tests depend on
its exact content, so run all tests after you change it.

## Extending mcat

### Add a built-in theme

1. Add base colours to `schemes` in `internal/theme/themes.go`. A light version is made for you.
2. Run the theme tests. They check the styles and the contrast.
3. Add the name to [Configuration](configuration.md#themes) and `config.example.yaml`.

### Add a key action

1. Add the key to `KeyMap` and `DefaultKeyMap` in `internal/keys`.
2. Add its name to `Actions`, so users can change it.
3. Add it to `FullHelp`, and to `buildHints` if it belongs on the hint line.
4. Handle it in `model.key` in `internal/ui/ui.go`.
5. Add it to `config.example.yaml`.

### Add a lint rule

Put line rules in the first loop of `Lint` in `internal/doc/lint.go`. Put structure rules in the
`ast.Walk` switch. Then add a test case and a row in [Usage](usage.md#lint).

### Add an editor line option

Add the editor to `fileArgs` in `internal/ui/editor.go` and a case to `TestEditorLine`.

### Draw another Mermaid type

Add it to `drawable` in `internal/doc/codebox.go`, but only when mermaid-ascii supports it.

## Keep docs lint-clean

One test checks `README.md`, `docs/` and `testdata/mermaid/`:

```sh
go test -run '^TestDocsLintClean$' ./internal/ui
```

## Local packaging

```sh
archive=$(./tools/package.sh)
python3 tools/smoke_package.py "$archive"
```

The second command needs Python 3.9 or newer. It checks the checksum, unpacks the archive, opens a file
and quits.

## Watch mcat through tmux

The tool in `tools/tmux-mcp` lets an AI assistant and you look at the same running mcat. It needs tmux
and `rsvg-convert`.

```sh
mkdir -p dist
(cd tools/tmux-mcp && go build -o ../../dist/mcat-tmux-mcp .)
codex mcp add mcat-tmux -- "$PWD/dist/mcat-tmux-mcp" "$PWD/mcat"
```

The assistant can then call `start`, `frame` (a picture of the screen) and `press` (send a key). To see
the same session, run `tmux -L mcat-review attach -t reader`. Press `Ctrl+b` then `d` to leave it.

The screenshots in this documentation were made with the same picture method.
