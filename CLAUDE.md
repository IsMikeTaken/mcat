# Working on mcat

mcat is a terminal Markdown viewer using one Go module at the repository root.

## Checks

```sh
go test ./...
go vet ./...
go build -o ./mcat .
./install.sh --dir /tmp/mcat-test && ./install.sh --dir /tmp/mcat-test --uninstall
```

Run concurrency-related tests with the race detector (`go test -race ./...`). Run renderer
equivalence tests when changing Glamour or Goldmark. Keep docs lint-clean
(`go test -run '^TestDocsLintClean$' .`). CI runs in `.github/workflows/ci.yml`.

The UI lives at the root. Rendering and lint live in `internal/doc`. Config,
themes, history, keys, and the cache have separate packages under `internal/`.
`install.sh` builds and installs the binary; `tools/package.sh` and
`tools/smoke_package.py` build and verify release archives; `tools/tmux-mcp` is a
separate Go module for live terminal review.
Maintain existing user-visible behavior when changing internal representations.
