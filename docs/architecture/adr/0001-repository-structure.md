# 0001. Repository Structure and Cross-Platform Decisions

Date: 2026-11-30

## Status

Accepted

## Context

`mcat` is a terminal reader for Markdown, MDX, and plain text written in Go.
Its entry point (`package main`) lives at the repository root alongside the
Bubble Tea UI model, while shared domain packages (`config`, `doc`, `history`,
`keys`, `lru`, `theme`) live under `internal/`.

We want a repository layout and release pipeline that:

1. Works identically on Linux, macOS, and Windows (`amd64` and `arm64`).
2. Requires only the standard `go` toolchain for local builds and tests.
3. Enforces formatting, linting, race detection, and release dry-runs in CI.

## Decision

- Keep the root `package main` entry point and `internal/` package boundaries so
  existing imports and tests remain intact.
- Isolate OS-specific primitives behind Go build tags (such as
  `internal/history/lock_unix.go` and `internal/history/lock_windows.go`) so
  `CGO_ENABLED=0` builds succeed on `linux`, `darwin`, and `windows`.
- Use `.golangci.yml` (v2), `.goreleaser.yaml` (v2), and GitHub Actions
  (`ci.yml`, `release.yml`) for automated verification and Semantic Versioning
  releases.

## Consequences

- Contributors on Windows, macOS, and Linux use the same `go` commands without
  platform-specific scripts or `make`.
- Every release tag `vX.Y.Z` produces verified cross-platform archives and
  `checksums.txt`.
