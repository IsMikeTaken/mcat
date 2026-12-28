# Code audit, October 2026

> **Historical page.** This is a record of a code check made in October 2026, before the current layout. It compares two older
> builds, `v1` and `v2`, which no longer exist. In short: the check found crashes, security issues and data
> loss risks, and all of them were fixed with tests. File names and numbers below are from that time.

This check looked at both builds with Go 1.27.3. It asked: is the code correct, needed, fast,
documented and tested, and what could cause problems later? Every finding was proved with a tool or a
test. The last section lists the commands.

## Verdict

The code was already in good shape, but it had risks. About 87% of it was covered by tests. It had two
crashes that anyone could cause, two known security problems in libraries it used, three ways to lose or
damage user data, and one speed test that always failed. All were fixed, each with a test. The code was
also split into smaller packages.

| Check | Before | After |
|-------|--------|-------|
| `go vet` | clean | clean |
| Tests (`-short`) | pass | pass, plus 11 regression tests and one extended |
| Race detector | clean | clean |
| Statement coverage | v1 87.9%, v2 86.2% | see [Coverage](#coverage) |
| `govulncheck` | 2 vulnerabilities reached from mark's code | none |
| `deadcode` | 3 dead functions, 2 only used by tests | none |
| `go fix -diff` (Go 1.27 modernizers) | 154 and 171 changed lines | no changes |
| Packages | one `package main` | `main` and six internal packages |
| Benchmarks | 11 of the whole app, one always failing (v2) | the app's, plus each module's |

## Defects found and fixed

Each problem was first reproduced. Each fix has a test that failed before the fix.

| # | Defect | Variants | Proof | Fix and test |
|---|--------|----------|-------|--------------|
| 1 | A document whose text contains `MARKCODEBLOCK0X` crashes the render; with a code block in it, that text is silently replaced by the block | both | `index out of range [0] with length 0` in `dropBoxes` | the placeholder tag grows until the source doesn't contain it; `TestPlaceholderInProse` |
| 2 | Help scrolled to its end, then a wider terminal, crashes `View` | both | `slice bounds out of range [72:22]` | the scroll is clamped whenever the help is rebuilt; `TestHelpScrolledThenWider` |
| 3 | A history file holding `null` crashes mark on quit | both | `encoding/json` decodes `null` into a nil map; writing to it panics | an empty history instead; `TestHistoryNull` |
| 4 | A hand-edited draft with an unknown colour name crashes the settings editor | v2 | a nil `*string` dereferenced in `configModel.theme` | unknown names are dropped on restore; `TestEditorDraftRefused` |
| 5 | A draft the editor can't restore, or can't read, is deleted with the user's unsaved changes | v2 | `dropDraft` and `os.Remove` on those paths | kept as `<draft>.bad`, and the message says where; `TestEditorDraftRefused` |
| 6 | Saving a symlinked config (a dotfiles repository) replaces the link with a file, and writes without syncing | both | `os.Rename` over the link | the link is resolved first, and the file is synced before the rename; `TestWriteAtomicKeepsSymlink` |
| 7 | A multi-GB file is read whole into memory before any limit applies | both | `io.ReadAll` before the size check | files over 16 MiB are refused; `TestTooLarge` |
| 8 | A file that changes and then fails to render is re-rendered every second | v2 | `checkDisk` compared against the last good render | a failed reload waits for the next change; `TestLiveReload` |
| 9 | `BenchmarkNavigate/picker-esc` always failed | v2 | it expected the old default theme | it asks `defaultSettings` |
| 10 | `BenchmarkConfig` measured a missing file | both | it loaded `config.example.yaml` relative to `v1/`, where there is none | it loads the real example (0.02 ms became 0.39 ms) |

The 16 MiB limit in #7 is not the formatting limit. Markdown over 2 MiB is shown as plain text. A file
shown that way uses about 13 times its size in memory, so 16 MiB already means about 200 MB.

## Dependencies and vulnerabilities

A dependency is a library that the program uses. The tool `govulncheck` found two security problems:

- **GO-2026-5970**, in `golang.org/x/text` v0.30.0: bad input could cause an endless loop. Fixed by
  updating to v0.43.0.
- **GO-2026-5320**, in `github.com/yuin/goldmark` v1.7.13: a risk when making web pages. mark does not
  make web pages, so the real risk was small. Fixed by updating to v1.8.6.

A third finding (GO-2025-4188, in logrus) was in code that mark never ran. It was updated anyway.

| Module | Before | After |
|--------|--------|-------|
| `github.com/yuin/goldmark` | v1.7.13 | v1.8.6 |
| `github.com/alecthomas/chroma/v2` | v2.20.0 | v2.27.0 |
| `github.com/AlexanderGrooff/mermaid-ascii` | 2026-09-08 | 2026-10-19 |
| `golang.org/x/text` | v0.30.0 | v0.43.0 |
| `golang.org/x/net` | v0.38.0 / v0.39.0 | v0.61.0 |
| `github.com/sirupsen/logrus` (indirect) | v1.9.0 | v1.10.2 |
| `go` directive (both modules, `go.work`) | 1.27.2 | 1.27.3 |

After the update, tests confirmed that pages look exactly the same. No new library was added.

One library is still a risk: mermaid-ascii, which draws the diagrams. It has no releases and only one
author, and it adds other libraries to the build. Keep its version fixed and read the changes before you
update it.

## Go 1.27

The code used no outdated features. The command `go fix` found some older styles, which were replaced:

- `wg.Add`, `go`, `wg.Done` became `sync.WaitGroup.Go`
- `strings.Split` in loops became `strings.SplitSeq`, and `slices.Backward` is used
- `sort.SliceStable` and `sort.Strings` became `slices.SortStableFunc` and `slices.Sort`
- some shorter forms for values, loops and errors, such as `errors.Is` and `errors.New`

After this, `go fix -diff ./...` reported nothing.

## Lines that weren't needed

The tool `deadcode` and a check of every use found code that was not needed:

- unused and deleted: `listBox` and `pal` (v1), `titled` (v2), and the `KeyMap.Mouse` field
- used only by tests and moved there: `optsNow`
- a repeated check, replaced by a call to `isExternal`
- two comments that were above the wrong function

After this, `deadcode` reported nothing.

## Structure

Before, each build was a single package of 7,700 (v1) or 11,200 (v2) lines. Every function could use
every other one. After the split, `main` held the user interface and six internal packages held the rest:

| Package | Holds | Imports |
|---------|-------|---------|
| `internal/doc` | loading, rendering, code boxes, lint (and v2's tables) | `theme`, `lru` |
| `internal/theme` | themes, HSL arithmetic, compiled styles (and v2's tokens) | nothing of mark's |
| `internal/config` | reading, resolving and writing config files | `keys`, `theme` |
| `internal/keys` | key bindings and rebinding | nothing of mark's |
| `internal/history` | where each folder was left | `config`, `doc` |
| `internal/lru` | the cache | nothing |

Nothing imported `main`. So background jobs could no longer use screen settings by mistake, because the
compiler stops it. Both builds had the same packages (see [Variants](variants.md)). The move was done with
a small tool, one package at a time, with tests after each step.

## Coverage

Coverage is the part of the code that tests run. Tests moved next to the code they test.

| Package | v1, own tests | v2, own tests |
|---------|--------------:|--------------:|
| `main` | 83.9% | 81.6% |
| `internal/doc` | 92.0% | 91.1% |
| `internal/config` | 81.1% | 82.5% |
| `internal/theme` | 63.4% | 90.0% |
| `internal/keys` | 92.2% | 93.2% |
| `internal/history` | 47.9% | 47.9% |
| `internal/lru` | 100% | 100% |
| **All tests, all packages** (`-coverpkg=./...`) | **88.0%** (was 87.9%) | **86.5%** (was 86.2%) |

Some packages are mostly tested through `main`. Counting all tests, `internal/history` reached 85% and
v1's `internal/theme` reached 97%. No test reached the program start, starting the editor or `--config`,
because they need a real terminal.

## Performance

Nothing got slower. A benchmark is a repeated speed test. Old and new code were run in turns, six rounds
each, because this laptop slows down when it gets hot.

| Benchmark (stress file unless named) | v1 before | v1 after | v2 before | v2 after |
|--------------------------------------|----------:|---------:|----------:|---------:|
| `Open/small` | 4.1 ms | 4.7 ms ~ | 6.0 ms | 6.7 ms ~ |
| `Open/diagrams` | 10.4 ms | 10.5 ms ~ | 9.7 ms | 10.3 ms ~ |
| `Open/stress` | 67 ms | 71 ms ~ | 84 ms | 87 ms ~ |
| `Glamour/single` | 99 ms | 99 ms ~ | 94 ms | 96 ms ~ |
| `Glamour/split` | 38 ms | 38 ms ~ | 38 ms | 36 ms ~ |
| `Lint` | 3.3 ms | 3.6 ms ~ | 3.3 ms | 3.4 ms ~ |

`~` means there was no real difference. One change helps every screen: a better sort cut the memory
requests while searching by 10% (775 to 694).

Each formatting run used a little more memory:

| Benchmark | Change | Cause |
|-----------|-------:|-------|
| `Open/small` | +250 KB (+20%) | the dependency upgrade: mermaid-ascii's newer version about 100 KB, x/text about 30 KB, goldmark 1.8 the rest |
| `Open/stress` | +1.5 MB (+3%) | the same |
| `Lint` | +38 KB (+5%) | goldmark 1.8 allocates larger AST nodes (`NewTextSegment`, `NewParagraph`, `NewTableCell`; found with `pprof -diff_base`) |

This is the price of fixing the goldmark security problem, and the memory is freed afterwards.

### Module benchmarks

Each package got its own speed tests. These results are for v1, the middle value of 6 runs.

| Package | Benchmark | Time | Memory | Allocations |
|---------|-----------|-----:|-------:|------------:|
| `internal/doc` | `Stages/parse` | 1.8 ms | 460 KB | 3.5k |
| | `Stages/lift` | 0.17 ms | 472 KB | 173 |
| | `Stages/draw` (diagrams cached) | 0.64 ms | 528 KB | 8.0k |
| | `Stages/drop` | 2.2 ms | 735 KB | 4.5k |
| | `Stages/index` | 1.9 ms | 499 KB | 7.2k |
| | `Stages/find` | 0.08 ms | 1.5 KB | 5 |
| | `Open/txt` | 1.4 ms | 350 KB | 7.7k |
| `internal/theme` | `NewStyles` | 15 µs | 1.6 KB | 81 |
| | `ColorOf` | 1.1 µs | 138 B | 3 |
| `internal/config` | `Config` (the example config) | 0.39 ms | 173 KB | 1.9k |
| `internal/history` | `Save` (200 entries) | 0.33 ms | 99 KB | 386 |
| `internal/lru` | `Cache/hit` | 19 ns | 0 | 0 |
| | `Cache/put-evict` | 94 ns | 64 B | 2 |
| `main` | `Paint` (one row, three highlights) | 9 µs | 8.7 KB | 30 |

Putting code boxes back into the formatted text (`Stages/drop`, 2.2 ms) takes more time than reading the
whole file. It is the first place to improve if opening files must be faster. v2 had the same tests, plus
`Tables` (0.5 ms) and `NewStyles`.

## Accepted risks

These were known and left as they were at that time:

- **Lint ran while the screen waited.** It took about 2 ms on a 100 KB file.
- **A crash in the code colour library would stop mark.** No input that causes this is known.
- **Glamour v2 asked for memory about four times as often as v1.** This happens inside the library.
- **One small cache function was only used by tests.**

## Repeat the audit

These commands were run in `v1` and `v2`. Those folders no longer exist.

```bash
go vet ./...
go test -short -cover ./...
go test -race -short ./...
go fix -diff ./...                                             # expect no output
go run golang.org/x/tools/cmd/deadcode@latest -filter '^mark2?(/|$)' .
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
go mod verify
go test -p 1 -run x -bench . -benchmem -count 6 ./... > new.txt
```

Compare results with [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat). Use `-p 1`,
otherwise tests run at the same time and slow each other down. See also [Performance](#performance).
