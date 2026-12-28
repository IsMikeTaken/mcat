# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.1] - not released yet

### Changed

- The code is organised in layers: `main.go` starts the program, and the user interface is in
  `internal/ui`. The program behaves as before
- The documentation is rewritten in simpler English, with screenshots
- A release is published only after the checks on `main` pass, and the same commit always builds the
  same archives

## [0.1.0] - 2026-12-28

The first public release. Version numbers start again here: the `1.0.0-beta` entries below came before it.
It holds everything in them, including beta9.10 to beta9.12, which were never released on their own.

## [1.0.0-beta9.12] - 2026-12-28

### Security

- Build with Go 1.27.5, which fixes GO-2026-7038 in `encoding/json`

## [1.0.0-beta9.11] - 2026-12-28

### Changed

- Screen frames draw faster: text width is measured once and with a shortcut for plain rows

## [1.0.0-beta9.10] - 2026-12-28

### Fixed

- A project's `.mcat.yaml` with `history.remember: false` no longer deletes the history of every folder
- `backspace` returns to the place you left, not the top of the file
- Links to repeated headings (`#setup-1`) work, and lint accepts them
- Lint finds trailing spaces in CRLF files, and no longer closes a code block at a fence with text after it
- Email autolinks open in the mail program

### Changed

- Bubble Tea updated to v2.4.1

## [1.0.0-beta9.9] - 2026-11-30

### Added

- Source code files open with colours

### Fixed

- Jumping from the Contents list with the mouse works correctly
- Safety improvements from the code audit

## [1.0.0-beta9.8] - 2026-11-30

### Fixed

- Resolve ancestor symlinks in `internal/config` for macOS temp/config paths
- Enforce LF line endings in `.gitattributes` for Windows `gofmt` checks
- Fix `golangci-lint-action` version input in `.github/workflows/ci.yml`

## [1.0.0-beta9.7] - 2026-11-30

### Added

- Cross-platform Windows file locking in `internal/history` (`lock_unix.go`, `lock_windows.go`)
- Open-source governance files, `.golangci.yml`, `.goreleaser.yaml`, `doc.go`, and `example_test.go`
- GitHub Actions CI (`ci.yml`) and release (`release.yml`) workflows
- Local `install.sh` installer script

## [1.0.0-beta9.6] - 2026-11-27

### Changed

- Consolidated `mcat` into the root Go module with live reader, settings, and theme editor
