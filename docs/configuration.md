# Configuration

mcat works without any settings. To change them, use the settings screen:

```sh
mcat --config            # settings for this folder, saved in ./.mcat.yaml
mcat --config --global   # settings for every folder
```

## Where settings are stored

| File | Used for |
|------|----------|
| the global file (see below) | your settings for every folder |
| `.mcat.yaml` in the folder where you start mcat | settings for that folder (the local file) |

The global file is `mcat/config.yaml` inside your system's settings folder:

| System | Global file |
|--------|-------------|
| Linux | `~/.config/mcat/config.yaml`, or under `XDG_CONFIG_HOME` if you set it |
| Windows | `%AppData%\mcat\config.yaml` |
| macOS | `~/Library/Application Support/mcat/config.yaml` |

Your themes and history are stored next to the global file. This page uses the Linux path in examples.

- The local file wins over the global file. Settings that it does not mention come from the global file.
- You can set `MCAT_CONFIG` to use another file as the global file.
- Every setting is optional. [`config.example.yaml`](../config.example.yaml) shows all of them.
- After you edit a file by hand, press `ctrl+r` in mcat.
- If a setting is wrong, mcat shows a message and uses the standard value. If the file is not valid
  YAML, the whole file is ignored.
- When mcat saves a setting, your comments stay in the file.

## Themes

```yaml
theme:
  name: harbor
```

Press `t` in mcat to try themes. The list has three groups: **Dark**, **Light** and **Custom** (your
own). Press `enter` to keep a theme, or `esc` to go back.

![The theme list](images/themes.png)

Every colour theme is checked so that text stays easy to read on its background.

| Theme | Look |
|-------|------|
| `monochrome` | your terminal's own colours |
| `ember` (standard) | warm grey, amber and teal |
| `harbor` | cool blue-grey, blue, mint and orange |
| `midnight` | deep blue with cyan, violet and amber |
| `grove` | moss grey, green, blue and gold |
| `orchid` | plum grey, pink, violet and apricot |
| `slate` | neutral grey, indigo, teal and coral |
| `aurora` | night blue, green, violet and magenta |
| `sakura` | soft grey, cherry pink, blue and green |
| `dune` | sand, burnt orange, teal and gold |
| `glacier` | ice grey, cyan, blue and rose |
| `copper` | brown, copper, steel blue and green |
| `phosphor` | green screen look: lime, aqua and amber |
| `letterpress` | paper tones, red headings and blue links |
| `tidepool` | sea grey, coral links and violet code |
| `lavender` | lilac grey, lavender, cyan and gold |

Each colour theme also has a light version, for example `harbor-light`.

![A light theme](images/light.png)

If your settings name a theme that does not exist, mcat asks if it should remove that line.

## Custom themes

You cannot change a built-in theme, but you can copy one and change the copy. Each of your themes is a
file in `~/.config/mcat/themes/`. The file name is the theme name.

```yaml
# ~/.config/mcat/themes/neon.yaml
from: midnight        # the theme to copy
markdown: dracula     # style: dark, light, dracula, tokyo-night, pink, ascii, notty
code: dracula         # any Chroma style, for example monokai, nord, github-dark
colors:
  accent: "hsl(312 100% 58%)"
  border_active: "#00f0ff"
  match: "#faff00"
```

Without `from:`, a theme starts from `monochrome`. You can also put themes under `themes:` in a settings
file. If a file and a setting have the same name, the file wins.

| Colour | Used for |
|--------|----------|
| `text` | text in the side lists |
| `muted` | folder names and less important text |
| `accent` | active titles, markers and keys |
| `border_active` / `border_inactive` | borders of the selected / other parts |
| `selection` | the current row and selected text |
| `match` | search matches |
| `code_border` | borders of code blocks |
| `warning` | warnings |

Write a colour as `#rgb`, `#rrggbb`, `hsl(h s% l%)`, or a terminal colour number from `0` to `255`.

mcat refuses these and tells you why:

- a theme with the same name as a built-in theme
- a theme file that is not valid YAML
- `theme.colors` (it would change a built-in theme)
- copying a theme that does not exist, or themes that copy each other
- an unknown style or an invalid colour

### Design tokens

A design token is one named colour for one purpose, for example "link" or "first heading". Each theme
has about forty of them. You can change single tokens with `tokens:`. Set `markdown: generated` or
`code: generated` to use these colours in headings and code too.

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

If you change `colors:`, the theme is rebuilt from those colours. To keep the rest of a design, change
`tokens:` instead.

## The config editor (mcat --config)

The settings are on the left. A live preview of mcat is on the right.

![The settings screen with a live preview](images/settings.png)

| Section | What you can change |
|---------|---------------------|
| Theme | name, base theme, Markdown style, code style, and whether to use it |
| Colours | the basic colours, or every design token |
| Layout | side width, document width, start position, copy message |
| History | remember your last file and position |
| Keys | select an action, press `enter`, then press the new key |

| Key | What it does |
|-----|--------------|
| `↑` `↓` | move between settings |
| `←` `→` (with `shift`: 10 steps) | change a value |
| `enter` | edit a name, theme, colour or key |
| `v` | switch between settings and preview on a small screen |
| `backspace` | undo the change to one colour or key |
| `a` | show the basic colours or all tokens |
| `p` | preview with fewer colours |
| `o` | preview the help or theme list |
| `ctrl+s` | save |
| `esc` / `q` | quit; mcat asks first when you have unsaved changes |

The colour picker has sliders for hue, saturation and lightness, a field for a colour code, and a
contrast check. Press `ctrl+y` to copy the colour code.

mcat keeps a draft of unsaved changes. If the program stops unexpectedly, the next start of the editor
offers to restore (`r`) or delete (`d`) the draft. Built-in themes are never changed: your changes are
saved as a new theme, such as `my-ember`.

## Key bindings

You can give any action other keys. The list you write replaces the standard keys for that action.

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
| screen parts | `next_pane` `prev_pane` `focus_files` `focus_contents` `focus_document` |
| links | `next_link` `prev_link` `links` `back` |
| headings | `headings` `next_heading` `prev_heading` |
| code blocks | `copy_block` |
| width | `toggle_width` |
| search | `find` `next_match` `prev_match` `clear` |
| theme list only | `next_group` `prev_group` |
| opening | `open_path` `quick_open` `search_folder` `forward` `bookmark` `bookmarks` |
| one file | `source` `goto_line` `filter_lines` `focus_block` `file_settings` |
| left side | `toggle_sidebar` `narrower_sidebar` `wider_sidebar` |
| other | `edit` `lint` `render` `theme` `help` `reload` `quit` |

Key names are the characters you type, plus `enter`, `esc`, `tab`, `shift+tab`, `backspace`, `up`,
`down`, `left`, `right`, `pgup`, `pgdown`, `home`, `end`, `" "` for space, and `ctrl+` or `alt+`
combinations. `L` means `shift+l`.

## Layout

```yaml
layout:
  sidebar_width: 30   # minimum width of the left side, 16 to 80
  focus: document     # where to start: files, contents or document
  max_width: 88       # maximum width of the text; 0 means no limit
  copy_popup: false   # show "copied" in the status line, not in a popup
  line_numbers: false # no line numbers beside code and data
  sidebar: tabs       # left (standard), right, or tabs: files and contents take turns
```

The standard side width is 24. The left side never uses more than half of the screen, and it is hidden
below 72 columns. On wide screens, the text stays at `max_width` and is centred, which is easier to
read. `line_numbers` and `sidebar` are not in the settings screen: change them in the file.

## Files

Use `files:` to say how some files are shown. Press `S` in mcat to write an entry for the open file, or
write them yourself:

```yaml
files:
  - match: "*.conf"          # the file name
    as: ini                  # read it as this format
  - match: "docs/*.md"       # with a `/`, the end of the path counts
    max_width: 0             # no limit
  - match: "data/*.txt"
    as: csv
    delimiter: ";"
    header: false            # the first row is data, not column names
  - match: "*.html"
    view: source             # show it as written
    line_numbers: false
```

| Setting | Values |
|---------|--------|
| `match` | a name or path. `*` stands for any text and `?` for one character |
| `as` | `markdown` `text` `code` `json` `jsonl` `yaml` `toml` `ini` `env` `csv` `tsv` `log` `diff` `html` `xml` `asciidoc` `rst` `epub` `docx` `odt` `image` `pdf` `binary` |
| `view` | `rendered` or `source` |
| `line_numbers` | `true` or `false` |
| `max_width` | widest text for these files; `0` means no limit |
| `delimiter` | the character between columns of a table |
| `header` | `false` when a table has no column names |

When more than one entry matches, the later one wins, setting by setting. The local file's entries come
after the global ones.

## Folders

```yaml
browse:
  hidden: true                 # list hidden files and folders too
  ignore: ["*.min.js", "dist"] # names or paths to leave out
```

The `.git` folder is never listed.

## History

```yaml
history:
  remember: true      # off by default
```

When `remember` is on, mcat saves which file you had open and where you were. The next time you open
the same file or folder, you continue at that place.

- The data is stored in `history/history.json` next to the global settings file.
- It holds at most 200 entries. Nothing else is recorded.
- `remember: false` in the **global** file deletes the history.
- `remember: false` in a folder's local file only stops saving there. It deletes nothing.
- Bookmarks are kept in `history/bookmarks.json`. You make them yourself with `m`, so they are saved and
  kept even when the history is off.
