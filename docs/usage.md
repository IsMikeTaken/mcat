# Usage

```bash
mcat                # browse the current directory
mcat docs/          # browse a directory (subfolders included)
mcat README.md      # open one file
mcat --config       # set up ./.mcat.yaml (the config editor); -c for short, -g/--global for the global file
mcat --help
mcat --version     # e.g. "mcat 1.0.0-beta1"; -v for short
```

## What mcat opens

- **A directory** shows the folder tree (folders start closed) and the open file's contents on the left.
  The sidebar widens to fit file names. Hidden folders, `node_modules` and `vendor` are skipped.
  The first file opened is a top-level one, so `mcat docs` opens `docs/README.md` or `docs/index.md`
  rather than something nested.
- **One file,** or a directory with just one, fills the whole screen.
- **`.md`, `.mdx` and `.markdown`** are rendered; **`.txt`** is drawn by Glamour like a document (theme margins,
  colour and wrapping) but nothing in it is read as markdown: every line, symbol and indent shows as
  written. Anything else, or a
  directory with nothing to show, exits with a message.
- **Files over 2 MiB** (markdown or `.txt`) open as raw text, which is fast, and the status line says
  `plain text mode: over the 2 MiB render limit · R renders it`. Press `R` to render it anyway: it renders
  in the background (a second or two for a few MB) while you keep reading, and mcat remembers the
  choice for the file until you quit. Find, lint and the editor
  work in plain text mode; headings and links need the rendered page.
- **Binary files** (a NUL byte in the first 1 KB) are refused with a message. Started on a directory,
  mcat opens the first file that isn't binary.
- **An empty file** shows "This file is empty" in the middle of the page.
- **Escape sequences** in a file are shown as `␛` and never reach your terminal.

## The screen

The viewer has a file tree, a heading list, and the rendered document.

```text
╭─ Files ────────╮╭─ guide/getting-started.md ─────────────────╮
│ ▸ guide/       ││                                            │
│   index.md     ││  rendered document                         │
╰────────────────╯│                                            │
╭─ Contents ─────╮│                                            │
│ › Getting st…  ││                                            │
╰────────────────╯╰────────────────────────────────────────────╯
 DOC  guide/getting-started.md                     1–28/80  0%
 ↑/↓ scroll  [/] link  o all links  ctrl+f find  ? help
```

- **Files** (top left): the folder tree. Moving onto a file previews it and keeps keyboard focus in the tree. Folder rows leave the last document visible. `›` marks the open file.
- **Contents** (bottom left): the open file's headings. Hover over a heading or move the selection with the keyboard to jump there. Focus stays in Contents so you can keep browsing.
- **Document** (right): the rendered file. Each pane's right border doubles as its scrollbar.
- **Status line:** the context (`FILES`, `OUTLINE`, `DOC`, or `FIND`, `THEME`, `LINT`, `LINKS`,
  `HELP` while one is open), the file, any message (or the plain text mode notice), and the visible
  line range.
- **Hint line:** the keys for what you are doing now. Press `?` for all of them.

Below 72 columns the sidebar hides and the document takes the whole width.

## Keys

Keys are grouped by where they work, the same way the `?` screen shows them. Press `?` anywhere: it
opens on the keys for the pane you are in, then the ones that work everywhere, and scrolls with
`↑` `↓` when it doesn't fit. The status line's second row always shows the few keys that matter right
now. These are the defaults; every one can be changed in the [config](configuration.md#key-bindings),
and both `?` and the hints show your own keys.

### Everywhere

| Key | Does |
|-----|------|
| `tab` / `shift+tab` | next / previous pane |
| `1` `2` `3` | go to the files, contents or document pane |
| `ctrl+f` `/` | find in the file (see [Find](#find)) |
| `]` / `[` | pick the next / previous link; `enter` in the document follows it |
| `o` | list every link in the file |
| `#` | filter the file's headings and jump to one, even without the sidebar |
| `}` / `{` | scroll to the next / previous heading |
| `y` | copy the code block on screen ([Copying code](#copying-code)) |
| `backspace` | back to the last file |
| `L` | lint the file ([Lint](#lint)) |
| `e` | edit the file ([Editor](#editor)) |
| `R` | render a file shown as plain text for being over 2 MiB |
| `t` | choose a theme |
| `w` | full width, or back to `max_width` (until you quit) |
| `ctrl+r` | reload the config file |
| `esc` | clear find, selection and the picked link |
| `?` | all keys, by section, then the files mcat reads and keeps ([History](configuration.md#history)) |
| `q` `ctrl+c` | quit |

### Files, contents and document

The three panes share their movement keys; `enter` and `←` do what fits the pane. The files and
contents lists show a page at a time: moving past the last row turns to the next page, and dots under
the list show which page you are on.

| Key | Files | Contents | Document |
|-----|-------|----------|----------|
| `↑` `k` / `↓` `j` | preview selected file | move up / down | scroll a line |
| `pgup` `b` / `pgdown` `space` `f` | page up / down | page up / down | scroll a page |
| `home` `g` / `end` `G` | first / last | first / last | top / bottom |
| `enter` `→` `l` | open the file, or open / close the folder | jump to the heading | follow the picked link |
| `←` `h` | close the folder, or go to its parent | | |
| `n` / `N` | | | next / previous match |

### Lists and pickers

These open over the document and take the keys until you close them. The heading list
(`#`) works like the find box: typing filters by any part of a title (titles that start with it come
first), `↑` `↓` choose, `enter` jumps and `esc` closes.

| Key | Find box | Link list (`o`) | Lint list (`L`) | Theme picker (`t`) |
|-----|----------|-----------------|-----------------|--------------------|
| typing | searches as you type | | | |
| `↑` `↓` | | choose | choose | preview a theme |
| `home` `end` | | first / last | | |
| `→` `l` `tab` / `←` `h` `shift+tab` | | | | dark / light / custom group |
| `enter` | keeps the matches | follows the link | shows the finding | keeps the theme |
| `e` | | | edits at that line | |
| `esc` | clears and closes | closes | closes | goes back to your theme |

With Contents focused, press `/` to filter headings in place. The pane shows the match count.
Use `↑` and `↓` to preview a section. Click a result or press `enter` to jump. Clearing the query or
pressing `esc` restores the original reading position.

In Links, press `y` to copy the full destination (the `copy_block` binding). Links shows the selected target at 18 rows or taller.
Lint shows the selected rule and finding at 14 rows or taller. Use `shift+←` and `shift+→` to read longer details.
In the theme picker, click a group tab or a palette row to preview it. Press `enter` to apply.
The swatches and miniature document use the selected palette. Press `/` to start a fuzzy search in the current group.
Type or paste a query and use the arrows to preview a result. Press `enter` to finish typing and
`enter` again to keep the theme. While typing, `esc` clears the filter. Outside the input it restores
the theme you opened the picker with.

Files render in the background, so mcat never stops responding to keys. While a file renders, the
current one stays on screen; if it takes more than 100 ms, the status line shows a spinner with
`rendering <file> · 1.2 s`, counting up. Status messages fade after 4 seconds; errors and warnings stay
until you press a key.
The last 8 renders are kept, so `backspace`, revisiting a file, and leaving the theme picker with `esc`
are instant. Moving through the tree loads the selected file immediately. Picking a local link with
`[` / `]` or in the `o` list renders its target ahead of time.

Changing theme or resizing the terminal redraws the panes at once. The document follows 150 ms after
the last change, so holding a key in the theme picker or dragging the window edge stays smooth.
[Performance](performance.md#limits-and-caching) explains why.

## Mouse

- Hover over a Contents row to show its heading in the reader while keeping navigation in Contents.
- The wheel scrolls the document, or turns the page of the list under the pointer.
- Hovering highlights what a click would act on: a file or heading row, a link, a row in the link,
  lint or heading list (click it to pick it), and in mcat a code block's label row, which says
  `click to copy`.
- Clicking focuses a pane, opens a file or folder, jumps to a heading, or follows a link
  (`ctrl+click` also follows a link).
- Dragging selects text and copies it to the clipboard when you let go. This needs a terminal with
  OSC 52 support, which kitty, Alacritty, Ghostty, WezTerm and foot have.

## Links

- Links to other `.md`, `.mdx`, `.markdown` and `.txt` files open in mcat, relative to the current file.
  `%20` and other escapes in paths are decoded.
- Links to headings (`#some-heading`, or `other.md#some-heading`) scroll to that heading. Anchors
  are GitHub style: lower case, spaces become `-`, punctuation is dropped, and a repeated heading gets
  `-1`, `-2` and so on.
- Web (`http`, `https`) and `mailto:` links open in your browser: the first installed command in
  `$BROWSER` if it is set (entries separated by `:`, a `%s` in one replaced by the link), otherwise the
  system's default browser (`xdg-open`, `open` on macOS). A browser that runs in the terminal (`w3m`,
  `lynx`, `links`, `elinks`, `browsh`, `carbonyl`) gets the terminal until you quit it, like the editor.
  Other kinds of link, such as `file://`, are never opened.
- `backspace` walks back through the files you came from, to where you were in each.

## Find

`ctrl+f` or `/` opens the find box. Matching is case-insensitive and every match in the file is
highlighted; the current one is underlined. `enter` closes the box and keeps the matches, so `n` and
`N` step through them. `esc` clears them.

a search that starts with `c:` or `code:` finds code blocks instead: the rest is a
case-insensitive regular expression matched against each block's language, then its code (searched as
plain text when it isn't a valid expression). `c:` alone finds every block, `c:go|rust` the Go and Rust
ones plus any whose code mentions them, `c:func \w+\(` blocks with a function. Each block's label row is
highlighted, `n` and `N` jump between blocks, and `y` copies the current one.

## Lint

`L` checks the open markdown file and lists what it finds. In the list:

- `enter` jumps to the finding in the rendered page and highlights it
- `e` opens your editor at that line
- `esc` closes the list

| Rule | Finds | Like markdownlint |
|------|-------|-------------------|
| `first-heading` | the file doesn't start with a `#` heading | MD041 |
| `heading-increment` | a heading level is skipped, e.g. `##` straight to `####` | MD001 |
| `single-h1` | more than one `#` heading | MD025 |
| `duplicate-heading` | two headings with the same anchor; `#name` reaches the first, `#name-1` the next | MD024 |
| `fence-language` | a code block without a language | MD040 |
| `unclosed-fence` | a code block that is never closed | |
| `link` | a link to a file or heading that doesn't exist, a link with no text, or no target | MD042 |
| `image-alt` | an image without alt text | MD045 |
| `trailing-space` | spaces at the end of a line (two spaces, a line break, are fine) | MD009 |
| `hard-tab` | a tab character | MD010 |
| `blank-lines` | more than one blank line in a row | MD012 |

Links to web pages are not checked, because that would need the network. Links to headings in other
files are checked against those files. `.txt` files are not linted.

## Editor

`e` suspends mcat and opens the file in `$VISUAL`, then `$EDITOR`, then the first of nano, vim and vi
that is installed. Flags in the variable are kept, e.g. `EDITOR="code -w"`. When the editor exits,
mcat reloads the file and keeps your place.

mcat also watches the open file: when it changes on disk (checked every second, and at once when the
terminal regains focus), it reloads and keeps your place. A deleted file stays on screen with a warning.

From the lint list, these editors open at the finding's line: vi, vim, nvim, nano, emacs, helix,
micro, kak, VS Code, Cursor, Zed and Sublime Text. Others open the file at the top.

## Copying code

`y` copies the first code block on screen, exactly as written in the file (tabs included),
and clicking a block's label row copies that block; after a code search (`c:`, see [Find](#find)) `y`
copies the current match. The block is highlighted and framed for a moment and a popup says
what was copied; with `copy_popup: false` the status bar says it instead
([Layout](configuration.md#layout)). Copying uses OSC 52, so the terminal must allow clipboard access.

## Mermaid

mcat draws three diagram types as text:

- flowcharts (`graph`, `flowchart`)
- sequence diagrams (`sequenceDiagram`)
- entity relationship diagrams (`erDiagram`)

Every other type, such as pie, gantt, class, state or git graph, is shown as its source in a box
labelled with the type, e.g. `mermaid · pie`. A diagram that fails to draw shows its source labelled
`mermaid · source`. [`testdata/mermaid/`](../testdata/mermaid/index.md) has an example of every
mermaid type.
