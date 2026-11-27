# Variants

This page records the two retired Mark builds. See [Performance](performance.md) for the current mcat baseline.

mark comes in two builds of the same viewer. They open the same files, take the same keys and read
the same config file. They differ in how the screen is drawn and in the libraries underneath, and
since mark2's redesign they cost about the same to run.

| | mark (`v1/`) | mark2 (`v2/`) |
|-|--------------|---------------|
| For | speed, large terminals, slow machines | a modern look on a normal machine, and remote sessions |
| Libraries | Bubble Tea v1, Lip Gloss v1, Bubbles v1 | Bubble Tea v2, Lip Gloss v2, Bubbles v2 |
| Drawing | Lip Gloss styles compiled to escape codes once per theme; frames joined as strings | Lip Gloss styles: small pieces rendered per frame, the busy ones (overlays, tables) compiled once per theme; rows joined as strings |
| Focused pane | brighter border; in `monochrome`, the others are faint | a `▌` marker and an accent label, a rail on the cursor row; unfocused lists keep a quiet cursor |
| Themes | the HSL schemes as nine-colour palettes with the nearest named markdown and code styles | the same schemes as full design tokens; markdown and code colours come from them too |
| Code and tables | glamour's | code on a surface with a rail and a label; tables with a bold header and one rule, no grid |
| Panes | each in a rounded box | no boxes: sections set apart by spacing and one thin rule, the document headed by its path |
| Reading width | the whole pane | capped at 88 columns (`layout.max_width`) and centred |
| Status bar | mode, file, message, position | mode, the heading being read, messages and line count; tinted when the terminal's background suits the theme |
| Lint and link lists | aligned text rows | tables with a header row and columns that stay put while scrolling |
| Overlays | spliced into the screen | over a dimmed screen, in a quiet rounded box with an accent title |
| Small terminals | squeezed | below 40×10, a note on the size it needs |
| Terminal output | changed lines redrawn | only changed cells sent |
| Markdown | Glamour v1 | Glamour v2: the same content; tables are sized slightly differently, and inline code is kept on one line with its padding |

## Measurements

Same machine (Intel Core i9-12900H, on battery), same file (the 100 KB stress file), runs alternating
between the variants so both saw the same conditions.

### End to end, in a terminal

`tools/compare.py` runs both binaries in a pseudo-terminal, types the same keys into each about 80
times a second, and measures the CPU time each process used (including Bubble Tea's screen renderer
and writing to the terminal) and the bytes it sent. Medians of 3 runs:

| 140×40 terminal | CPU per key, mark | mark2 | Bytes out, mark | mark2 |
|-----------------|------------------:|------:|----------------:|------:|
| 300 single-line scrolls | 1.59 ms | 1.59 ms | 8.5 MB | 42 KB |
| 60 page jumps | 3.64 ms | 3.48 ms | 896 KB | 77 KB |
| 40 theme picker steps | 6.19 ms | 5.95 ms | 1.6 MB | 156 KB |
| 40 link list steps | 5.79 ms | 5.46 ms | 337 KB | 14 KB |
| help opened and closed 30 times | 4.23 ms | 3.88 ms | 1.3 MB | 121 KB |
| first frame | 63–65 ms | 47–66 ms | | |

| 220×60 terminal | CPU per key, mark | mark2 | Bytes out, mark | mark2 |
|-----------------|------------------:|------:|----------------:|------:|
| 300 single-line scrolls | 2.64 ms | 2.17 ms | 24.7 MB | 43 KB |
| 60 page jumps | 4.91 ms | 3.89 ms | 1.9 MB | 118 KB |
| 40 theme picker steps | 8.77 ms | 6.47 ms | 3.9 MB | 155 KB |
| 40 link list steps | 7.67 ms | 5.96 ms | 289 KB | 17 KB |
| help opened and closed 30 times | 5.35 ms | 4.70 ms | 1.3 MB | 192 KB |
| first frame | 80–82 ms | 49–50 ms | | |

### Drawing one frame

The app benchmarks in each variant (`perf_test.go`), medians of three runs each, alternating:

| | mark | mark2 | |
|-|-----:|------:|-|
| one frame (`View/plain`) | 0.28 ms | 0.29 ms | 1.03× |
| with find highlights (`View/find`) | 0.35 ms | 0.35 ms | 1.00× |
| with the help overlay (`View/help`) | 0.80 ms | 0.75 ms | 0.93× |
| with the link list (`View/links`) | 0.76 ms | 0.99 ms | 1.31× |
| with the theme picker (`View/picker`) | 0.47 ms | 0.57 ms | 1.21× |
| a theme step (`ThemeStep`) | 0.63 ms | 0.73 ms | 1.15× |
| going back to a cached file (`Navigate/back`) | 0.26 ms | 0.27 ms | 1.06× |
| rendering the document (`Open/stress`) | 49 ms | 48 ms | 0.99× |
| start-up to the first frame (`Startup`) | 4.7 ms | 4.7 ms | 1.00× |

## How mark2 got here

The first mark2 drew every pane as a Lip Gloss box on every frame (`Style.Render` with borders,
widths and padding, `JoinHorizontal`, a compositor for overlays, `lipgloss/table`). That cost 7–11×
mark's frame time and 1.6–3.3× its CPU per key. Three changes closed the gap:

1. **The redesign removed most of the work.** Without boxes around every pane, the body is rows joined
   as strings; the overlay dims the screen and splices its box in, instead of compositing cells. A
   frame went from 3.7 ms to 0.3 ms.
2. **Busy overlays use compiled styles.** The overlay frame, the tables and the theme picker draw on
   every keypress; they now use their Lip Gloss styles compiled to escape codes once per theme, and
   the tables lay out columns themselves rather than through `lipgloss/table`, whose fitting
   re-measured every cell on every frame. The link list went from 7.5 ms to 1 ms.
3. **The capped reading width.** On terminals wider than 100 columns the document is rendered and drawn
   at 100 columns, so mark2 does less work there than mark, which uses the whole width. Part of mark2's
   lead on the 220×60 terminal, and its quicker first frame, comes from this rather than from faster
   code; with `max_width: 0` it draws as much as mark does.

Bubble Tea v2's renderer keeps the screen as cells and sends only those that changed, which is why
mark2 sends 10× to 600× fewer bytes to the terminal than mark.

## Choosing

- **mark** for the classic look: boxed panes, the full terminal width for the document, and the
  smallest set of dependencies (Glamour v1 and the v1 Charm libraries).
- **mark2** for the modern look, a readable line length on wide terminals, and remote sessions, where
  its small output matters most.

Speed is no longer a reason to pick one: they are within a few percent per frame, and end to end
mark2 is as fast or faster. Both read `~/.config/mark/config.yaml`, so you can switch between them
freely.

## Measuring again

```bash
go build -C v1 -o ../mark . && go build -C v2 -o ../mark2 .
python3 tools/compare.py ./mark ./mark2 testdata/edge-cases/stress-long.md
python3 tools/compare.py --size 220x60 ./mark ./mark2 testdata/edge-cases/stress-long.md
go test -C v1 -run x -bench View -benchmem . && go test -C v2 -run x -bench View -benchmem .
```

`tools/compare.py` answers the terminal queries a real terminal would (background colour, cursor
position, device attributes): mark waits for the background colour when it starts.

mark's benchmarks set Lip Gloss v1 to a true-colour profile (`perf_test.go`, and
`internal/doc/helpers_test.go` for the render benchmarks). Without a terminal it
would drop every colour code, which made its frames look cheaper than they are on a real terminal;
Lip Gloss v2 always emits colour.
