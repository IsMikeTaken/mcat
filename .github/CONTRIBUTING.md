# Contributing to mcat

Thank you for helping with mcat.

## What you need

- Go `1.27.5` or newer (the same as in `go.mod`)
- Git
- [golangci-lint](https://golangci-lint.run/) `v2.16.0`, if you want to run the code checks yourself

## Check your change

Run these on Linux, macOS or Windows:

```sh
gofmt -s -w .
golangci-lint run ./...
go test -race ./...
```

On Windows without C support (CGO), leave out `-race`. The same checks run on GitHub for
every pull request, on all three systems.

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

If your change affects the built program, add a line under `Unreleased` in
`CHANGELOG.md`. The version itself changes when we [make a release](../docs/development.md#make-a-release).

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
