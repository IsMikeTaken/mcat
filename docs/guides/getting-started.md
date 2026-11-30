# Getting Started

This guide covers installing, running, and verifying `mcat` from a local
checkout on Linux, macOS, or Windows.

## Prerequisites

- Go `1.27.4` or newer

## Install

Build and install `mcat` natively with `go`:

```sh
go install .
```

Or build a binary in the current directory:

```sh
go build -o mcat .
```

## Run

```sh
mcat                # browse the current directory
mcat docs/          # browse documentation
mcat README.md      # open a single file
mcat --config       # open the live settings and theme editor
```

## Verify

Run formatting, static analysis, and tests from the repository root:

```sh
gofmt -s -w .
go vet ./...
go test -race ./...
```
