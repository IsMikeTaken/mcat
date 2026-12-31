# Development

## Build and test

You need Go `1.27.5` or newer.

```sh
go build -o ./mcat .
./install.sh          # install to ~/.local/bin (or use --dir or --prefix)
go test ./...
golangci-lint run ./...
```

CI uses [golangci-lint](https://golangci-lint.run/) `v2.16.0`. Use the same version to get the same result.

## Checks and builds on GitHub

| Stage | When | What happens |
|-------|------|--------------|
| CI | a pull request is opened or changed | the tests and the code checks |
| Build | a pull request is merged into `main` | GoReleaser compiles for all systems, and the downloads are started |
| Release | after that build, if the version in `main.go` is new | GoReleaser publishes the archives |

The checks for a pull request are in `.github/workflows/ci.yml`:

- **Tests** on Linux, macOS and Windows. On Linux they also run with the race detector and measure coverage.
- **Code quality:** formatting, tidy module files, and golangci-lint with the rules in `.golangci.yml`.
- **Security:** `govulncheck` looks for known problems in the libraries.

The build and the release are in `.github/workflows/build.yml`. The archives are unpacked and started on
all three systems before anything is published.

**Development builds** have a version such as `1.0.1-dev.abc1234`. You can download them for five days
from the page of the build, under Artifacts.

**Same input, same result.** Tool versions, actions and the Go version are fixed, and release archives
built twice from one commit are identical. To update a tool, change its version in the workflow files.
Two things can still change a result: `govulncheck` reads a list of known problems that grows over time,
and GitHub updates its machines.

## Make a release

1. Set `version` in `main.go`. A test tells you which pages name the version too.
2. In `CHANGELOG.md`, move the notes from `Unreleased` to a new section with the version and the date.
   These notes appear on the release page.
3. Open a pull request and wait until the checks pass.
4. Merge it. The build publishes the release and makes the tag, such as `v1.0.1`.

Nothing is published if the checks did not pass, if a download does not start, or if the changelog has no
section for the version. Bring the branch up to date with `main` before you merge: the release also stops
if `main` has files that were not tested together. A version such as `1.1.0-beta.1` becomes a pre-release.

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
tools/             scripts for CI and releases, and the tmux review tool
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

After you change `internal/ui/load.go`, `internal/lru` or `internal/doc`, also run:

```sh
go test -race ./...
```

After you update Glamour or Goldmark, also run the test below. `TestNothingIsFetched` checks that a new version
does not start to load pictures from the network.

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
   there), and to `buildHints` in the same file if it belongs on the hint line.
4. Handle it in `internal/ui/keys.go`.
5. Add it to `config.example.yaml`, [Configuration](configuration.md#key-bindings) and
   [Usage](usage.md#keys).

### Add a file type

1. Add the format and its file endings in `internal/doc/format.go`.
2. Read it in `Load` (`internal/doc/doc.go`). Turning it into Markdown, or into lines, is usually enough.
   Everything that comes from the file must pass through `clean`.
3. Add a row to the table in `TestFormats`, and to [Usage](usage.md#what-mcat-opens).

### Add a lint rule

Rules are in `internal/doc/lint.go`: some look at single lines, others at the structure of the document. Then add a test case and a row in [Usage](usage.md#lint).

### Add an editor line option

Add the editor to `fileArgs` in `internal/ui/editor.go` and a case to `TestEditorLine`.

### Draw another Mermaid type

Add it to `drawable` in `internal/doc/codebox.go`, but only when mermaid-ascii supports it.

## Keep docs lint-clean

One test checks `README.md`, `docs/` and `testdata/mermaid/`:

```sh
go test -run '^TestDocsLintClean$' ./internal/ui
```

## Build the downloads yourself

With [GoReleaser](https://goreleaser.com/) `v2.20.7` you can make the same archives as CI. The script
then checks one of them, unpacks it, opens a file and quits. It needs Python 3.12 or newer.

```sh
MCAT_VERSION=1.0.1 goreleaser release --snapshot --clean
python3 tools/smoke_archive.py dist/mcat_*_linux_amd64.tar.gz
```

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
