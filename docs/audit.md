# Code audit, October 2026

An audit of both variants against Go 1.27.3: are the APIs used correctly, is every line needed, is
it fast, is it documented and tested, does it follow common Go practice, and what in it is a risk for
future work. Every finding below was checked with a tool or a test, not taken on trust. The last
section has the commands, so the audit can be repeated.

## Verdict

Before the audit the code was in good shape but not risk-free. It passed `go vet` and the race
detector, its tests covered about 87% of statements, and it used no deprecated API. But it had two
crashes anyone could trigger, two vulnerabilities in code it calls, three ways to lose or corrupt
user data, and one benchmark that always failed. All of these are fixed, each with a regression
test. The code is also split into packages that can be tested and benchmarked on their own.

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

Each was reproduced first: by a probe test run through `go test -overlay`, which leaves the
repository untouched, or by reading the code against the language or library rules. Each fix comes
with a test that failed before it.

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

16 MiB in #7 is not the render limit. Over 2 MiB, markdown is still shown as plain text. Shown that
way, a file costs about 13 times its size in memory, so 16 MiB already means about 200 MB.

## Dependencies and vulnerabilities

`govulncheck` found two vulnerabilities in code that mark calls:

- **GO-2026-5970**, `golang.org/x/text` v0.30.0: an infinite loop on invalid input, reached from
  `main` through `fmt`. Fixed in v0.39.0. mark now uses v0.43.0.
- **GO-2026-5320**, `github.com/yuin/goldmark` v1.7.13: cross-site scripting in goldmark's HTML
  renderer, reached through `ast.Walk`. A terminal viewer writes no HTML, so the real risk was
  small. Fixed in v1.7.17. mark now uses v1.8.6.

A third finding, GO-2025-4188 in logrus, sat in a package mark imports but never calls. logrus is now
at v1.10.2 anyway, so `govulncheck` reports nothing at all.

| Module | Before | After |
|--------|--------|-------|
| `github.com/yuin/goldmark` | v1.7.13 | v1.8.6 |
| `github.com/alecthomas/chroma/v2` | v2.20.0 | v2.27.0 |
| `github.com/AlexanderGrooff/mermaid-ascii` | 2026-09-08 | 2026-10-19 |
| `golang.org/x/text` | v0.30.0 | v0.43.0 |
| `golang.org/x/net` | v0.38.0 / v0.39.0 | v0.61.0 |
| `github.com/sirupsen/logrus` (indirect) | v1.9.0 | v1.10.2 |
| `go` directive (both modules, `go.work`) | 1.27.2 | 1.27.3 |

The upgrade had to keep the pages identical. `TestChunkedRender` and `TestEveryCutPoint` compare the
parallel render with Glamour byte for byte, and they pass on the new versions. `go mod verify`
reports every module verified. No new direct dependency was added.

One dependency stays a risk. mermaid-ascii has no releases, only commits, and one author. It pulls
logrus, gookit/color and testify into the build: its `pkg/graph` imports testify outside its tests.
It is the only way mark draws diagrams. Keep it pinned and read its diffs before updating.

## Go 1.27

Nothing in the code is deprecated. No `ioutil`, `interface{}`, `math/rand` v1, `os.IsNotExist` or
`reflect` misuse, and every benchmark already used `b.Loop`. The Go 1.27.3 `go fix` modernizers
found some older forms, now replaced:

- `wg.Add`, `go`, `wg.Done` → `sync.WaitGroup.Go` (Go 1.25)
- `strings.Split` in loops → `strings.SplitSeq` (Go 1.24); `slices.Backward`
- `sort.SliceStable`, `sort.Strings` → `slices.SortStableFunc`, `slices.Sort`, which are typed and
  skip reflection. One of them sorts highlights for every row drawn.
- composite literals that spelled out promoted fields (v2 `tokens.go`), shortened as Go 1.27 allows
- loops over an index → `range` over an int; `err == io.EOF` → `errors.Is`;
  `len([]rune(s))` → `utf8.RuneCountInString`; `fmt.Errorf` without verbs → `errors.New`

`go fix -diff ./...` now reports nothing in either module.

## Lines that weren't needed

`deadcode` (golang.org/x/tools) and a check of every caller found these:

- dead, now deleted: `listBox` and `pal` (v1), `titled` (v2), and the `KeyMap.Mouse` field, which
  was written and never read (both)
- used only by tests, now moved into tests: `optsNow`
- the same check written out by hand next to `isExternal`, now calling it (both `lint.go`, v1 `ui.go`)
- two doc comments in v1's `ui.go` that sat on the wrong function

`deadcode` now reports nothing in either module.

## Structure

Before, each variant was one `package main` of 7,700 (v1) and 11,200 (v2) lines. Every function could
reach every other, and benchmarks could only go through the whole app. Now `main` holds the UI and
six internal packages hold the rest:

| Package | Holds | Imports |
|---------|-------|---------|
| `internal/doc` | loading, rendering, code boxes, lint (and v2's tables) | `theme`, `lru` |
| `internal/theme` | themes, HSL arithmetic, compiled styles (and v2's tokens) | nothing of mark's |
| `internal/config` | reading, resolving and writing config files | `keys`, `theme` |
| `internal/keys` | key bindings and rebinding | nothing of mark's |
| `internal/history` | where each folder was left | `config`, `doc` |
| `internal/lru` | the cache | nothing |

Only `main` imports Bubble Tea, and nothing imports `main`. The rule that render jobs never read the
global `styles` used to hold by convention. Now the compiler enforces it, because `internal/doc` can't
see `main`'s variables. Exported names drop the package's name (`doc.Load`, `config.Path`,
`history.Save`), and every one has a doc comment. Both variants have the same packages; the
differences are the same as before (see [Variants](variants.md)).

The move was done with a small type-checked tool rather than by search and replace. It exported what
`main` uses, qualified those references, and refused to run while an import cycle or a shadowed name
remained. Each package was a separate step, with the tests run between steps.

## Coverage

Tests now live with the package they test. `main` keeps the tests that drive the model like a user.
`go test -cover ./...` reports per package, and the new packages measure on their own tests:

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

`internal/history` and v1's `internal/theme` are mostly covered from `main`: the history through the
UI tests, v1's theme swatches through the picker. Counted with every test, they reach 85% and 97%.
The code that no test reaches is the same as before: `main` itself, `Init`, starting the editor and
`--config`, which need a real terminal or editor.

## Performance

Nothing got slower. Timings were compared by building the test binaries of the baseline commit and
of the final code, and running them in turns, six rounds of 15 iterations each. That way both saw
the same machine state. Run back to back instead, this laptop's thermal throttling moved single
benchmarks by up to 3×, in either direction.

| Benchmark (stress file unless named) | v1 before | v1 after | v2 before | v2 after |
|--------------------------------------|----------:|---------:|----------:|---------:|
| `Open/small` | 4.1 ms | 4.7 ms ~ | 6.0 ms | 6.7 ms ~ |
| `Open/diagrams` | 10.4 ms | 10.5 ms ~ | 9.7 ms | 10.3 ms ~ |
| `Open/stress` | 67 ms | 71 ms ~ | 84 ms | 87 ms ~ |
| `Glamour/single` | 99 ms | 99 ms ~ | 94 ms | 96 ms ~ |
| `Glamour/split` | 38 ms | 38 ms ~ | 38 ms | 36 ms ~ |
| `Lint` | 3.3 ms | 3.6 ms ~ | 3.3 ms | 3.4 ms ~ |

~ means benchstat found no significant difference (p > 0.05 in every row). The frame benchmarks
(`View`, `Scroll`, `Navigate`, `ThemeStep`, `Resize`) run the same code paths as before. One change
helps every frame: sorting highlights with `slices.SortStableFunc` cut `View/find` allocations by
10% (775 to 694).

Memory per render rose a little, and the cause of each rise is known:

| Benchmark | Change | Cause |
|-----------|-------:|-------|
| `Open/small` | +250 KB (+20%) | the dependency upgrade: mermaid-ascii's newer version about 100 KB, x/text about 30 KB, goldmark 1.8 the rest |
| `Open/stress` | +1.5 MB (+3%) | the same |
| `Lint` | +38 KB (+5%) | goldmark 1.8 allocates larger AST nodes (`NewTextSegment`, `NewParagraph`, `NewTableCell`; found with `pprof -diff_base`) |

This is the price of closing the goldmark vulnerability, and it is garbage collected after the
render. The placeholder fix also compiled a regexp for every render at first. The default tag's
regexp is now compiled once.

### Module benchmarks

Each package now has its own benchmarks, so a change can be measured where it is made. v1, medians
of 6 (`-p 1`):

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

Dropping the boxes into Glamour's output (`Stages/drop`, 2.2 ms) costs more than parsing the whole
file. It strips styles and measures each placeholder line, and frames each box with Lip Gloss. That
is the next place to look if first renders need to get faster. v2 has the same benchmarks, plus
`Tables` (the stress file's tables, 0.5 ms) and `NewStyles` for a designed and a derived theme.

## Accepted risks

- **Lint runs on the UI loop.** `L` lints the open file inside `Update`, reading each linked file.
  That takes about 2 ms on the 100 KB stress file (`BenchmarkLint`), well under a frame. A
  background job would need its own message and test plumbing, which isn't worth it at that cost.
- **A panic in chroma would crash mark.** The workers that draw code boxes don't recover, unlike the
  mermaid drawing. No input that panics chroma is known.
- **Glamour v2 allocates about four times what v1 does** for the same page (`Glamour/single`, 2.1 M
  against 0.68 M allocations). That cost is inside Glamour, not mark.
- **`lru.Cache.Len` is used only by tests.** It is kept as a small part of the cache's API.

## Repeat the audit

Run these from the repository root, in each of `v1` and `v2`:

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

Compare benchmark runs with [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat). Use
`-p 1`: without it, `go test` runs the packages' benchmarks at the same time, and they slow each other
down by a factor of three. This laptop also slows down under minutes of load, so to compare two
versions, build both test binaries and run them in turns, as described under
[Performance](#performance).
