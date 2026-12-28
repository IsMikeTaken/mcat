# Variants

> **Historical page.** This page describes two older builds, called mark and mark2, that existed before mcat. They are no longer
> maintained. In short: both were similar in speed, and mcat continues from mark2. The commands below no
> longer work.

See [Performance](../performance.md) for current results.

mark came in two builds of the same viewer. They opened the same files, used the same keys and read the
same settings file. They drew the screen differently and used different library versions. After mark2
was redesigned, both cost about the same to run.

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

All tests used the same computer (Intel Core i9-12900H, on battery) and the same 100 KB test file. The
two builds were run in turns, so both had the same conditions.

### End to end, in a terminal

A script (`tools/compare.py`) ran both programs in a simulated terminal and typed the same keys, about
80 per second. It measured the processor time each one used and the number of bytes sent to the screen.
The numbers are the middle value of 3 runs.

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

Each build had its own speed tests. These are the middle values of three runs each.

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

The first version of mark2 drew every part of the screen as a separate box, every time. That made each
screen 7 to 11 times slower than mark, and each key press used 1.6 to 3.3 times more processor time.
Three changes fixed this:

1. **A simpler design.** Without boxes, the screen is just rows of text joined together. Drawing one
   screen went from 3.7 ms to 0.3 ms.
2. **Prepared styles.** Popups and tables are drawn on every key press. Their styles are now prepared
   once per theme. The link list went from 7.5 ms to 1 ms.
3. **A limit on text width.** On terminals wider than 100 columns, mark2 draws text at 100 columns, so
   it has less work than mark. With `max_width: 0` it does as much work as mark.

mark2 also sends only the parts of the screen that changed. So it sends 10 to 600 times fewer bytes.

## Choosing

- **mark** had the classic look: boxes, full terminal width and the fewest libraries.
- **mark2** had the modern look, easier line lengths on wide screens, and worked better over a slow
  remote connection.

Speed was no longer a reason to choose one. Both read `~/.config/mark/config.yaml`.

## Measuring again

These commands worked when both builds existed:

```bash
go build -C v1 -o ../mark . && go build -C v2 -o ../mark2 .
python3 tools/compare.py ./mark ./mark2 testdata/edge-cases/stress-long.md
python3 tools/compare.py --size 220x60 ./mark ./mark2 testdata/edge-cases/stress-long.md
go test -C v1 -run x -bench View -benchmem . && go test -C v2 -run x -bench View -benchmem .
```
