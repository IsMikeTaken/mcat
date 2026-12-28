# Usage

```sh
mcat                # read the current folder
mcat docs/          # read a folder, including subfolders
mcat README.md      # read one file
mcat --config       # change settings; -c for short, -g or --global for the global file
mcat --help         # show help
mcat --version      # show the version, for example "mcat 0.1.0"; -v for short
```

## What mcat opens

| You give it | What you see |
|-------------|--------------|
| a folder with several files | a file list, a list of headings, and the document |
| one file, or a folder with one file | the document on the full screen |
| `.md`, `.mdx`, `.markdown` | formatted Markdown |
| `.txt` | the text exactly as written, with the theme's colours and margins |
| source code and settings files | the code with colours |

Good to know:

- Folders are closed when mcat starts. mcat skips hidden folders and folders with downloaded or built
  files, such as `node_modules`, `vendor`, `bin`, `obj`, `target`, `dist` and `build`.
- In a folder, mcat first opens a file from the top level, not from a subfolder.
- **Large files** (over 2 MiB) open as plain text, because that is fast. Press `R` to format the file
  anyway. You can keep reading while mcat works. Files over 16 MiB are not opened.
- **Binary files** (files that are not text) are refused with a message.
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

When the terminal is narrower than 72 columns, the left side is hidden.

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
| `backspace` | go back to the previous file |
| `L` | [lint](#lint) the file |
| `e` | open the file in your [editor](#editor) |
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

## Mouse

- The wheel scrolls the document or a list.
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

`y` copies the first code block on the screen, exactly as written in the file. After a code search, it
copies the current match. A small message confirms what was copied.

## Mermaid

mcat draws these diagram types as text:

- flowcharts (`graph`, `flowchart`)
- sequence diagrams (`sequenceDiagram`)
- entity relationship diagrams (`erDiagram`)

Other types, such as pie or Gantt charts, are shown as their source code with a label. The folder
[`testdata/mermaid/`](../testdata/mermaid/index.md) has an example of every type.
