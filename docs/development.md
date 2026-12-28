# Development

## Build and test

You need Go `1.27.5` or newer.

```sh
go build -o ./mcat .
./install.sh          # install to ~/.local/bin (or use --dir or --prefix)
go test ./...
go vet ./...
```

## Checks and builds on GitHub

| Stage | When | What happens |
|-------|------|--------------|
| Pull request | a pull request is opened or changed | all checks, and a test build |
| Development build | a push to `main` | all checks, unless these files passed before, and a build you can download |
| Stable build | a tag such as `v0.1.1` | no tests: it publishes a commit whose checks on `main` passed |

The checks in `.github/workflows/ci.yml` are:

- tests with the race detector and coverage
- formatting, tidy module files, golangci-lint (which includes `go vet`), and `go vet` for `tools/tmux-mcp`
- `govulncheck`, which looks for known security problems
- a macOS compile, the GoReleaser config and the test of the release gate

**Each set of files is checked once.** After a successful check, CI stores a small marker named after
the Git tree (a fingerprint of all files). When a pull request is merged and `main` has the same files,
the checks are skipped. A marker is kept for 90 days.

**Development builds** are stored with the workflow run for 5 days. Their version looks like
`0.1.1-dev.abc1234`. The build runs at the same time as the checks, so only use one from a green run.

**To release**, set `version` in `main.go`, push to `main`, then push the tag with the same number. The
release workflow waits for the checks and stops if they did not pass, or if the numbers differ. A tag
such as `v0.2.0-beta.1` becomes a pre-release.

**Same input, same result.** Tool versions, actions and the Go version are fixed, and release archives
built twice from one commit are identical. To update a tool, change its version in the workflow files.
Two things can still change a result: `govulncheck` reads a list of known problems that grows over time,
and GitHub updates its `ubuntu-24.04` machines.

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
3. Add it to the help screen (`sections` in `internal/ui/help.go`; a test checks that every action is
   there), and to `buildHints` in `internal/ui/ui.go` if it belongs on the hint line.
4. Handle it in `model.key` in `internal/ui/ui.go`.
5. Add it to `config.example.yaml`, [Configuration](configuration.md#key-bindings) and
   [Usage](usage.md#keys).

### Add a file type

1. Add the format and its file endings in `internal/doc/format.go`.
2. Read it in `Load` (`internal/doc/doc.go`). Turning it into Markdown, or into lines, is usually enough.
   Everything that comes from the file must pass through `clean`.
3. Add a row to the table in `TestFormats`, and to [Usage](usage.md#what-mcat-opens).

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
