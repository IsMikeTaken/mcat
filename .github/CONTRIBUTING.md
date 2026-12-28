# Contributing to mcat

Thank you for your interest in contributing to `mcat`!

## Prerequisites

- Go `1.27.5` or newer (matching `go.mod`)
- Git

No `make`, shell script, or platform-specific wrapper is required for local development or testing.

## Local Development & Testing

Run all checks natively with `go` on Linux, macOS, or Windows:

```sh
gofmt -s -w .
go vet ./...
go test -race -v ./...
```

On Windows without CGO enabled, omit `-race`:

```powershell
go test -v ./...
```

Run the documentation lint check after editing `README.md` or anything under `docs/`:

```sh
go test -run "^TestDocsLintClean$" .
```

## Examples & Documentation

- Add runnable `Example*` tests with verified `// Output:` comments in `*_test.go` where appropriate.
- Document every exported type, function, constant, and package with `godoc` comments.
- Keep `docs/` and `README.md` lint-clean.

## Commit Messages

Follow [Conventional Commits](https://www.conventionalcommits.org/):

- `feat:` new user-facing capability
- `fix:` bug fix
- `perf:` performance improvement
- `docs:` documentation updates
- `test:` adding or updating tests
- `refactor:` code restructuring without behavior change
- `ci:` CI/CD workflow or tooling updates
- `chore:` maintenance tasks
