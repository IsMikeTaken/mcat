# 0001. Repository structure and cross-platform decisions

Date: 2026-11-30

## Status

Accepted. The part about the top folder was replaced by [ADR 0002](0002-layered-layout.md).

## Context

mcat is a terminal reader for Markdown, MDX and plain text, written in Go. At the time, the program
start and the user interface were both in the top folder. Shared packages (`config`, `doc`, `history`,
`keys`, `lru`, `theme`) were under `internal/`.

We wanted a layout and release process that:

1. works the same on Linux, macOS and Windows (`amd64` and `arm64`)
2. needs only the standard Go tools
3. checks format, code quality, race conditions and releases automatically

## Decision

- Keep the program start in the top folder and the shared packages under `internal/`.
- Put code for one operating system in separate files, so the program builds without C code
  (`CGO_ENABLED=0`) on all three systems.
- Use golangci-lint, GoReleaser and GitHub Actions for checks and releases.

## Consequences

- Everyone uses the same `go` commands, without extra scripts or `make`.
- Every new version creates archives and a `checksums.txt` file.
- At first, releases were built for Linux and Windows only. Version 1.0.1 added macOS, and tests on all
  three systems.
