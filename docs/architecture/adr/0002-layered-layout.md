# 0002. Layered code layout

Date: 2026-12-28

## Status

Accepted

## Context

The top folder held the program start and about thirty files of user interface code. New readers could
not easily see where the parts began.

## Decision

- Keep only `main.go` in the top folder. It holds the version values, because builds set them there.
- Move the user interface and command line into `internal/ui`, with one public function, `Run`.
- Keep the core packages under `internal/` as they were.
- Keep `testdata/` in the top folder, because core and interface tests share it.

We did not split `internal/ui` further. The viewer and settings editor share much state, and splitting
them would need changes to the logic. Inside the package, the largest files were later split by subject.

## Consequences

- The program behaves as before.
- Test and benchmark commands for the interface use `./internal/ui` instead of `.`.
