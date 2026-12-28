# Contributing to mcat

Thank you for helping with mcat.

## What you need

- Go `1.27.5` or newer (the same as in `go.mod`)
- Git

You do not need `make` or extra scripts.

## Check your change

Run these on Linux, macOS or Windows:

```sh
gofmt -s -w .
go vet ./...
go test -race -v ./...
```

On Windows without C support (CGO), leave out `-race`:

```powershell
go test -v ./...
```

If you edit `README.md` or files in `docs/`, also run:

```sh
go test -run "^TestDocsLintClean$" ./internal/ui
```

## Where code goes

Screens and keys belong in `internal/ui`. Everything else belongs in the core packages under
`internal/`. See [Architecture](../docs/architecture.md).

## Writing

- Add a short comment to every public type, function, constant and package.
- Write documentation in clear, simple English.
- Add `Example` tests with checked `// Output:` comments where they help.

## Version numbers

If your change affects the built program, raise `version` in `main.go` and add a line to
`CHANGELOG.md`. Changes to documentation or tests only do not need this.

## Commit messages

Use [Conventional Commits](https://www.conventionalcommits.org/):

| Start | For |
|-------|-----|
| `feat:` | a new feature |
| `fix:` | a bug fix |
| `perf:` | better speed |
| `docs:` | documentation |
| `test:` | tests |
| `refactor:` | code changes without a change in behaviour |
| `ci:` | automated checks |
| `chore:` | other upkeep |
