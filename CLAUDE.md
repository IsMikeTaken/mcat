# Working on mcat

mcat is a terminal Markdown viewer using one Go module at the repository root.

## Checks

```sh
go test ./...
go vet ./...
go build -o ./mcat .
```

Run concurrency-related tests with the race detector. Run renderer equivalence
tests when changing Glamour or Goldmark. Keep docs lint-clean.

The UI lives at the root. Rendering and lint live in `internal/doc`. Config,
themes, history, keys, and the cache have separate packages under `internal/`.
Maintain existing user-visible behavior when changing internal representations.
