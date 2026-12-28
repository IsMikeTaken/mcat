# Configuration

mcat works without a config file. To set one up:

```bash
mcat --config            # edit settings and make a theme, with a live preview
# add --global for the global file instead of ./.mcat.yaml
```

- **Two files.** The global file is `$XDG_CONFIG_HOME/mcat/config.yaml` (usually
  `~/.config/mcat/config.yaml`), or the file `MCAT_CONFIG` points to. A local `.mcat.yaml` in the folder
  you start mcat from is read on top of it: what the local file sets wins, the rest comes from the
  global one, and custom themes and keys from both are kept.
- **Remembered settings.** Picking a theme with `enter` in the `t` picker saves it as `theme.name`, in
  the local file when there is one, otherwise the global one; `esc` saves nothing. Saving keeps the
  rest of the file, comments included (blank lines and quoting may be tidied).
- **Everything is optional.** [`config.example.yaml`](../config.example.yaml) lists every option with
  its default.
- **Reloading:** press `ctrl+r` in mcat after editing.
- **Mistakes** show in the status line, and that one setting keeps its default. A file that is not
  valid YAML is ignored as a whole, with one message.

## Themes

```yaml
theme:
  name: harbor
```

Press `t` for the theme picker. It has three groups, **Dark**, **Light** and **Custom** (your own
themes), and its own keys, which only work while it's open:

| Key | Does |
|-----|------|
| `→` / `l` / `tab` | next group |
| `←` / `h` / `shift+tab` | previous group |
| `↑` `↓` | move; the theme under the cursor is applied at once |
| `enter` | keep the theme |
| `esc` | go back to the theme you had |

A theme picked with `enter` is saved as `theme.name` (see above). `monochrome` is listed in both
Dark and Light, since it uses your terminal's own colours.

The built-in themes are made in HSL: each is a neutral hue and three accent hues, and every colour is
taken from those at fixed lightness steps and then moved until it reads at a set contrast against the
background the theme is made for (WCAG ratios: body text 12:1 or more, muted text 6:1, links, accents,
code and states 7:1, code comments 4.5:1, faint text 3:1, pane edges 1.5:1, and text on every
highlight 7:1). Each comes in a dark version and a `-light` one for light terminals.

| Theme | Character |
|-------|-----------|
| `monochrome` | your terminal's own colours: bold, faint and reverse only |
| `ember` (mcat's default) | warm paper greys, amber for "you are here", teal links, terracotta code |
| `harbor` | cool blue-grey, one clear blue, mint and orange |
| `midnight` | deep indigo with cyan, violet and amber |
| `grove` | moss greys, green, sky blue and gold |
| `orchid` | plum greys, pink, violet and apricot |
| `slate` | near-neutral greys, indigo, teal and coral |
| `aurora` | night-sky blue, aurora green, violet and magenta |
| `sakura` | blossom greys, cherry pink, sky blue and leaf green |
| `dune` | sand, burnt orange, oasis teal and gold |
| `glacier` | ice greys, glacier cyan, deep blue and rose |
| `copper` | smoky brown, copper, steel blue and patina green |
| `phosphor` | a green screen: lime, aqua and amber |
| `letterpress` | warm paper tones, carmine headings, ink-blue links and ochre code |
| `tidepool` | marine greys, sea-glass headings, coral links and violet code |
| `lavender` | lilac greys, lavender, cyan and gold |

Each also comes as `ember-light`, `harbor-light`, and so on. In mcat their markdown and code colours
come from the same design tokens as the panes, so the whole screen reads as one design; mcat uses the
same nine colours with the nearest named markdown and code styles.

**Missing themes.** When the config names a theme that doesn't exist (one that was renamed or is no
longer built in), or holds one of your themes that copies such a theme, mcat ask at start
(and after `ctrl+r`) whether to remove it: `y` takes `theme.name` or the theme out of the config file,
or deletes the theme's file in `themes/`, keeping the rest of the file and its comments; `n` keeps
everything and asks again next time. Until then the default theme is shown. `mcat --config` asks the
same in its footer.

Each theme colours the panes, the status line and highlights, and comes with a matching style for
code and for the markdown itself. `monochrome` uses no colours at all, only bold, faint and reverse
in your terminal's own colours and font. The color themes supply a page background. On a terminal of matching brightness,
mcat blends a little of the terminal background into the page. A light theme on a dark terminal
uses its own light page, and a dark theme on a light terminal uses its own dark page.

## Custom themes

Built-in themes can't be changed. To make your own, copy one with `from:` and list only what you want
different. Each of your themes is a file in the `themes` folder beside the global config,
`~/.config/mcat/themes/`, named after the theme: `themes/neon.yaml` is the theme `neon`. You can copy
a built-in theme or one of your own; without `from:` a theme copies `monochrome`. Your themes show up
in the `t` picker and can be used as `theme.name`. `?` in mcat lists the folder under FILES.

```yaml
# ~/.config/mcat/themes/neon.yaml
from: midnight
markdown: dracula     # markdown style: dark, light, dracula, tokyo-night, pink, ascii, notty
code: dracula         # code style: any chroma style, e.g. monokai, nord, github-dark
colors:
  accent: "hsl(312 100% 58%)"
  border_active: "#00f0ff"
  match: "#faff00"
```

```yaml
# ~/.config/mcat/themes/neon-quiet.yaml
from: neon            # a copy of your own copy
colors:
  accent: "#9a7fb8"
```

A config file can also hold themes under `themes:`, keyed by name, which suits a project's
`.mcat.yaml`. A theme file of the same name wins, with a message.

| Colour | Used for |
|--------|----------|
| `text` | sidebar text |
| `muted` | folder names, key descriptions, inactive titles |
| `accent` | active titles, markers, keys, the status mode |
| `border_active` / `border_inactive` | focused / other pane borders |
| `selection` | cursor row, selected text, picked link, the line a lint finding jumps to |
| `match` | find matches |
| `code_border` | code block borders |
| `warning` | config and editor warnings |

Colours are `#rgb`, `#rrggbb`, `hsl(h s% l%)` (or `hsl(h, s%, l%)`, read as `#rrggbb`), or an ANSI
number `0`–`255`. These are refused, each with a message in
the status line:

- a custom theme named like a built-in one
- a theme file that isn't valid YAML (that theme is skipped)
- `theme.colors`, which would change a built-in theme
- a copy of a theme that doesn't exist
- themes that copy each other in a loop
- an unknown `markdown` or `code` style, or a colour that isn't valid (that one value keeps the copied theme's)

### Design tokens

mcat draws everything from about forty design tokens per theme. `tokens:` in a custom theme changes
them over the copied theme's own (or, for a palette theme, those derived from its nine colours), and
`generated` as the `markdown` or `code` style draws headings, inline code and syntax colours from
them too. `mcat --config` lists every token with a swatch.

```yaml
# ~/.config/mcat/themes/warm.yaml
from: ember
markdown: generated
tokens:
  accent: "#e0a050"
  h1: "hsl(40 100% 92%)"
  syntax:
    keyword: "#d9a556"
```

Changing one of the nine `colors:` of a mcat theme replaces its own design with one derived from the
palette; change its `tokens:` to keep the rest of it.

## The config editor (mcat --config)

A form on the left, the real mcat on the right drawing a sample page (headings, lists, tasks, a quote,
a table, code, a diagram, find matches and a picked link) in the theme as you change it.

| Section | Editable settings |
|---------|-------------------|
| Theme | Custom name, base theme, Markdown style, syntax style, and whether to make the saved theme active. |
| Colours | Nine palette colours or individual design tokens, including heading, pane, search and syntax colours. |
| Layout | Sidebar width, document width limit, starting pane and copy popup. |
| History | Remember the last file and reading position. |
| Keys | Press `enter` on an action, then press the new key to replace its shortcut list. Use YAML for multiple shortcuts on one action. |

The live preview reflects theme and width changes. Open a reader after saving to try the starting
pane, copy popup, history and shortcuts. `p` and `o` change the preview's colour depth and overlay
for the current editing session.

| Key | Does |
|-----|------|
| `↑` `↓` | move between settings |
| `←` `→` (`shift` ×10) | change a choice or a number |
| `enter` | edit: the name, the theme it is based on (opens a theme popup), a colour (opens the colour picker), a key (press the new key) |
| `v` | switch between form and preview below 100 columns and 24 rows |
| `backspace` | revert the selected colour or key to its saved value |
| `a` | show the 9 palette colours or every design token |
| `p` | preview as truecolor, 256, 16 or no colour |
| `o` | preview with no overlay, the help, or the theme picker |
| `ctrl+s` | save |
| `esc` / `q` | quit; with unsaved changes it asks to save or discard |

Press `enter` on a width to type or paste a number. Invalid entries display the allowed range.
For settings with a list of choices, press `enter` to open the list and `/` to filter it.
Accept a value with `enter` or discard the field edit with `esc`. Use `ctrl+s` to save the draft.

The theme popup lists the themes in Dark, Light and Custom tabs (`←` `→` or `tab`), each with its
colours. Press `/` to filter the group and `enter` to finish typing. The preview shows the theme under the cursor as you move; `enter` keeps it, `esc` goes back.

The colour picker has hue, saturation and lightness sliders (keys, or click and drag), a hex field
(paste works, an ANSI number is kept as one), swatches from the theme, the terminal's 16 colours and
your recent picks, and the contrast against what the colour is read on, with a warning under 4.5:1.

The colour picker shows a text sample. Press `ctrl+y` to copy the current hex colour.

The editor keeps an unsaved draft per config file in `drafts/` beside the global config.
A draft can only be restored for its original config file. If the editor closes without
saving (the terminal closed, the
process killed), opening the editor for that config offers the changes back: `r` restores, `d` discards. Saving,
discarding or quitting cleanly removes the file. The sample page lives in `.preview/` there while the
editor runs. Two editors open at once share both.

Saving writes only what changed, into the file being edited; theme changes go to the theme's own
file in the themes folder. A built-in theme is never changed: the draft is saved as your theme
(`my-ember` by default, so `themes/my-ember.yaml`) and used as `theme.name` unless you say no.

## Key bindings

Map an action to a list of keys. Listing an action replaces its default keys; actions you leave out
keep theirs. The key hints and the `?` overlay show your keys.

```yaml
keys:
  quit: [q, ctrl+q]
  next_link: [tab]
  prev_link: [shift+tab]
  next_pane: [ctrl+w]
  lint: [ctrl+l]
```

| Group | Actions |
|-------|---------|
| moving | `up` `down` `page_up` `page_down` `top` `bottom` `open` `collapse` |
| panes | `next_pane` `prev_pane` `focus_files` `focus_contents` `focus_document` |
| links | `next_link` `prev_link` `links` `back` |
| headings | `headings` `next_heading` `prev_heading` |
| code blocks | `copy_block` |
| width | `toggle_width` |
| find | `find` `next_match` `prev_match` `clear` |
| theme picker only | `next_group` `prev_group` |
| other | `edit` `lint` `render` `theme` `help` `reload` `quit` |

Key names: letters, digits and symbols as typed (`L` is shift+l), plus `enter` `esc` `tab` `shift+tab`
`backspace` `up` `down` `left` `right` `pgup` `pgdown` `home` `end`, `" "` for space, and
`ctrl+` / `alt+` combinations. An unknown action, or an action with an empty list, is reported and
ignored.

## Layout

```yaml
layout:
  sidebar_width: 30   # minimum, 16-80; the sidebar widens to fit file names
  focus: document     # pane focused at start: files, contents or document
  max_width: 88       # widest the document's lines get; 0 for no limit
  copy_popup: false   # say "copied" in the status bar instead of a popup
```

The default width is 24, and out-of-range values are clamped to 16–80. The sidebar never takes more
than half the screen, and below 72 columns it hides and the document takes the whole width. mcat
also widens it to 28 from 120 columns and 32 from 160, and never leaves the document fewer than 48. Without
`focus`, mcat starts in the files pane, or in the document when there is no sidebar.

`max_width` controls the viewer. On a terminal wider than that, mcat keeps the
document's lines to that width and centres them, which reads better and renders faster. It is 88 by
default; 0 turns the limit off, and values from 1 to 39 are refused.

`copy_popup` controls the viewer. When `y` copies a code block, mcat frames the block for a moment
and a small popup in the corner says what was copied. Set it to `false` to get the same note in the
status bar instead. The settings editor has it as "copy popup".

## History

```yaml
history:
  remember: true      # off by default
```

With `remember` on, mcat remember, for each file or folder you open from the command line,
which file was open when you quit and where you were in it. Quitting includes being ended by SIGINT,
SIGTERM, SIGHUP (the terminal closed) or SIGQUIT; only SIGKILL, which can't be caught, loses it. Opening the same path again starts there:
in the folder's last file (if it is still there), at the same heading and as far below it as before,
or at the same line in a file without headings.

It is kept in `history/history.json` beside the global config (`~/.config/mcat/history/history.json` on
Linux), as
JSON: per opened path, the file, the heading's title and occurrence, the offset, the top line and when
it was saved. It holds the 200 most recently opened paths. Nothing else is recorded.

Setting `remember: false` in the global config, by hand or with "remember place" in `mcat --config -g`,
deletes `history.json` and the empty `history` folder the next time mcat starts, reloads its config
(`ctrl+r`) or the editor saves. A project's `.mcat.yaml` that turns it off only stops recording there
and deletes nothing. While it is on, the `?` screen's FILES segment shows where the file is.
A separate empty lock file coordinates concurrent saves.
