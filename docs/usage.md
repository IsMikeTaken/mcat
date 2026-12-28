# Usage

```sh
mcat                # read the current folder
mcat docs/          # read a folder, including subfolders
mcat README.md      # read one file
mcat render a.csv   # print a file as mcat draws it, then stop
git diff | mcat     # read what another command prints
mcat --config       # change settings; -c for short, -g or --global for the global file
mcat --help         # show help
mcat --version      # show the version, for example "mcat 0.1.0"; -v for short
```

## What mcat opens

| You give it | What you see |
|-------------|--------------|
| a folder with several files | a file list, a list of headings, and the document |
| one file, or a folder with one file | the document on the full screen |
| `.md`, `.mdx`, `.markdown` | formatted Markdown. In MDX, component tags are shown as code |
| `.txt`, and files such as `README` or `LICENSE` | the text exactly as written |
| source code | the code with colours and line numbers |
| JSON, YAML, TOML, INI, `.env` | the code, with a list of the keys. JSON on one line is laid out on several |
| CSV and TSV | a table. The first row stays at the top |
| logs (`.log`) and JSON lines (`.jsonl`, `.ndjson`) | one event per line, errors and warnings in colour |
| diffs and patches | old and new line numbers, side by side when the screen is wide |
| XML | the code, with a list of the elements |
| HTML, AsciiDoc, reStructuredText | formatted text, like Markdown |
| EPUB, Word (`.docx`), OpenDocument (`.odt`) | the text, headings, lists, tables and links |
| PNG, JPEG, GIF, WebP pictures | a small preview made of coloured blocks |
| PDF and other binary files | the name, type and size. `e` opens the file in its own app |

Press `s` to see any of these as it is written, and `s` again to go back.

The formats with their own layout (HTML, AsciiDoc, reStructuredText, EPUB and Word) are simplified:
mcat shows the text and its structure, not the design. You can read a file as another format with
`mcat --as json data.txt`, or for one file in its [settings](#settings-for-one-file).

Good to know:

- Folders are closed when mcat starts. mcat skips hidden files and folders, and folders with
  downloaded or built files, such as `node_modules`, `vendor`, `bin`, `obj`, `target`, `dist` and
  `build`. `.env` files are listed. You can [change this](configuration.md#folders).
- In a folder, mcat first opens a file from the top level, not from a subfolder.
- **Large files** (over 2 MiB) open as plain text, because that is fast. Press `R` to format the file
  anyway. You can keep reading while mcat works. Files over 16 MiB are not opened.
- **Empty files** show "This file is empty".
- A file cannot change your terminal. Special control codes are shown as `␛`.

## The screen

![The main screen with the file list, headings and document](images/viewer.png)

- **Files** (top left): the folders and files. When you move to a file, you see a preview.
- **Contents** (bottom left): the headings of the open file. Move to a heading to jump there.
- **Document** (right): the file. The right border also shows your position.
- **Status line:** where you are (for example `FILES`, `DOC` or `FIND`), the current heading, messages
  and the number of lines.
- **Hint line:** the keys that are useful right now.

You can change the left side:

- `ctrl+b` hides it and shows it again.
- `<` and `>` make it narrower or wider. You can also drag its right edge with the mouse.
- In the [settings file](configuration.md#layout) you can put it on the right, or show the files and
  the headings as two tabs.

When the terminal is narrower than 72 columns, the left side is hidden. `ctrl+b` opens it over the
document, and it closes again when you open something.

## Keys

Press `?` at any time to see all keys. These are the standard keys. You can
[change them](configuration.md#key-bindings).

### Everywhere

| Key | What it does |
|-----|--------------|
| `tab` / `shift+tab` | next / previous part of the screen |
| `1` `2` `3` | go to files, contents or document |
| `ctrl+f` `/` | [search](#find) |
| `]` / `[` | select the next / previous link; `enter` in the document opens it |
| `o` | list all links |
| `#` | search the headings and jump to one |
| `}` / `{` | jump to the next / previous heading |
| `y` | [copy a code block](#copying-code) |
| `backspace` / `ctrl+]` | go back to the previous file / forward again |
| `ctrl+p` | [open a file](#open-and-search) of this folder by part of its name |
| `ctrl+o` | open any path |
| `ctrl+s` | search all files of the folder |
| `m` / `M` | [bookmark](#bookmarks) this place / list the bookmarks |
| `s` | show the file as written, and back |
| `S` | [settings for this file](#settings-for-one-file) |
| `:` | go to a line number |
| `&` | [show only the lines](#one-file-at-a-time) that contain a text |
| `z` | [focus](#one-file-at-a-time) a code block, table or record |
| `ctrl+b`, `<`, `>` | hide, narrow or widen the left side |
| `L` | [lint](#lint) the file |
| `e` | open the file in your [editor](#editor), or in its own app |
| `R` | format a large file that is shown as plain text |
| `t` | choose a theme |
| `w` | use the full width, or go back to your maximum width |
| `ctrl+r` | read the settings file again |
| `esc` | clear the search and the selection |
| `?` | help |
| `q` `ctrl+c` | quit |

### Moving

| Key | Files | Contents | Document |
|-----|-------|----------|----------|
| `↑` `k` / `↓` `j` | move and preview | move | scroll one line |
| `pgup` `b` / `pgdown` `space` `f` | page up / down | page up / down | scroll one page |
| `home` `g` / `end` `G` | first / last | first / last | top / bottom |
| `enter` `→` `l` | open file or folder | jump to heading | open the selected link |
| `←` `h` | close folder, or go up | | |
| `n` / `N` | | | next / previous match |

### Lists and popups

Some lists open over the document. They use the keyboard until you close them.

| Key | Search box | Link list (`o`) | Lint list (`L`) | Theme list (`t`) |
|-----|------------|-----------------|-----------------|------------------|
| typing | searches at once | | | |
| `↑` `↓` | | choose | choose | preview a theme |
| `home` `end` | | first / last | | |
| `←` `→` `tab` | | | | dark, light or your own |
| `enter` | keep the matches | open the link | show the problem | keep the theme |
| `e` | | | edit at that line | |
| `esc` | clear and close | close | close | go back to your old theme |

More details:

- The heading list (`#`) filters while you type.
- When **Contents** is selected, `/` filters the headings in place. `esc` brings you back to where you
  were.
- In the link list, `y` copies the full link address.
- In the lint list, `shift+←` and `shift+→` let you read long messages.
- In the theme list, press `/` to search for a theme by name.

### Waiting and messages

Files load in the background, so mcat always reacts to your keys. If loading takes a while, the status
line shows a spinner and the time. Normal messages disappear after 4 seconds. Errors and warnings stay
until you press a key.

## Open and search

- **Quick open** (`ctrl+p`): type part of a file name, then press `enter`.
- **Open a path** (`ctrl+o`): type any path. `~` is your home folder, and other paths start at the
  folder of the open file. `tab` completes the name. To browse another folder, type it with a `/` at
  the end and choose `browse this folder`.
- **Search the folder** (`ctrl+s`): type a text and press `enter`. Capital letters do not matter.
  `enter` on a result opens the file at that line, with the matches marked. `backspace` brings you back
  to the results. `ctrl+e` opens your editor at the line. The search reads text files only, not the
  text inside EPUB or Word files, and stops after 1000 results.

## Bookmarks

Press `m` to remember the place you are reading. Press `M` to see your bookmarks. There, `enter` opens
one and `d` removes it. Bookmarks are stored in `history/bookmarks.json`, next to your global settings.
They stay when the history is off.

## One file at a time

- **Wide lines** are not cut off. When the document is selected, `→` and `←` move sideways, and so does
  `shift` with the mouse wheel. In a table they move one column at a time.
- **Go to a line:** press `:`, type the number and press `enter`.
- **Show only some lines:** press `&`, type a text and press `enter`. This works for code, data, logs,
  diffs and tables. `esc` shows all lines again.
- **Focus:** put a code block or a table at the top of the screen (or search for something in it) and
  press `z`. It fills the screen at its full width. In a CSV file, `z` shows one row as a list of names
  and values. In a JSON lines file, it shows one event laid out in full. `z` or `esc` goes back.
- **Keys of a data file:** in the Contents list of a JSON, YAML, TOML, INI or XML file, `y` copies the
  full name of the key, such as `server.port`.

## Settings for one file

Press `S` to change how the open file is shown. Choose a row and press `enter`, or use `←` and `→`:

| Row | What it changes |
|-----|-----------------|
| view | formatted, or as written |
| line numbers | on or off |
| width | the widest the text gets |
| read as | the format mcat uses for this file |
| save for | this file only, or all files with the same ending |
| save in | the folder's settings file or your global one |

You see the result at once. Choose `save` and press `enter` to keep it. `esc` closes the list, and
your changes then last until you quit. See [files](configuration.md#files) for the saved form.

## Print or pipe

`mcat render` prints a file and stops. It is useful in scripts and previews.

```sh
mcat render README.md            # formatted, with colours
mcat render README.md > out.txt  # without colours
mcat render --width 60 a.md      # 60 characters wide
mcat render --source data.json   # as written
curl -s example.com/a | mcat render --as json -
```

The options are `--source`, `--plain` (no colours), `--color` (colours even into a file), `--width n`
and `--as format`.

You can also pipe text into the viewer: `git diff | mcat`. mcat guesses the format; `--as` sets it.
Nothing of piped text is saved in the history.

## Mouse

- The wheel scrolls the document or a list. With `shift`, it moves wide lines sideways.
- Drag the edge of the left side to resize it.
- Click to select a part of the screen, open a file, jump to a heading or follow a link.
- Move the pointer over a line in Contents to see that part of the document.
- Click the label of a code block to copy the code.
- Drag over text to select and copy it.

Copying needs a terminal that supports clipboard access (called OSC 52), such as kitty, Alacritty,
Ghostty, WezTerm or foot.

## Links

- Links to other files open in mcat.
- Links to headings, such as `#install` or `other.md#install`, jump to that heading. To write one, use
  lower case, replace spaces with `-` and remove punctuation. When two headings have the same name, add
  `-1`, `-2` and so on, as GitHub does.
- Web and mail links open in your browser or mail program. mcat first uses the `BROWSER` setting of
  your system, then the standard browser. Other link types, such as `file://`, are never opened.
- `backspace` goes back to the previous file, at the place where you left it.

## Find

Press `ctrl+f` or `/` to search. Capital letters do not matter. Press `enter` to keep the matches, then
use `n` and `N` to move between them. Press `esc` to clear them.

![Search matches marked in a document](images/find.png)

To search **code blocks**, start with `c:` or `code:`. The text after it can be a regular expression:

```text
c:            all code blocks
c:go|rust     Go and Rust blocks
c:func \w+\(  blocks that contain a function
```

## Lint

Press `L` to check the open Markdown file. `enter` jumps to the problem, `e` opens your editor at that
line, and `esc` closes the list.

![The lint list](images/lint.png)

| Rule | Problem it finds | Same as markdownlint |
|------|------------------|----------------------|
| `first-heading` | the file does not start with a `#` heading | MD041 |
| `heading-increment` | a heading level is missing, for example `##` then `####` | MD001 |
| `single-h1` | more than one `#` heading | MD025 |
| `duplicate-heading` | two headings with the same link name | MD024 |
| `fence-language` | a code block without a language | MD040 |
| `unclosed-fence` | a code block that is never closed | |
| `link` | a broken link, or a link without text or address | MD042 |
| `image-alt` | an image without a description | MD045 |
| `trailing-space` | spaces at the end of a line (two spaces are allowed) | MD009 |
| `hard-tab` | a tab character | MD010 |
| `blank-lines` | more than one empty line in a row | MD012 |

Web links are not checked, because mcat does not use the network. Only Markdown files are checked.

## Editor

Press `e` to open the file in your editor. mcat uses the `VISUAL` setting, then `EDITOR`, then `nano`,
`vim` or `vi`. Options are kept, for example `EDITOR="code -w"`. When you close the editor, mcat loads
the file again and keeps your place.

mcat also notices when the open file changes on disk, and loads it again.

From the lint list, these editors open at the right line: vi, Vim, Neovim, nano, Emacs, Helix, micro,
Kakoune, VS Code, Cursor, Zed and Sublime Text.

## Copying code

`y` copies the first code block on the screen, exactly as written in the file. In a code or data file,
that is the whole file. After a code search, it copies the current match. A small message confirms what was copied.

## Mermaid

mcat draws these diagram types as text:

- flowcharts (`graph`, `flowchart`)
- sequence diagrams (`sequenceDiagram`)
- entity relationship diagrams (`erDiagram`)

Other types, such as pie or Gantt charts, are shown as their source code with a label. The folder
[`testdata/mermaid/`](../testdata/mermaid/index.md) has an example of every type.
