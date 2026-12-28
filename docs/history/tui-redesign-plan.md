# mcat UI component migration plan

> **Historical page.** This is the plan that led to the current user interface (version `1.0.0-beta8`). In short: it replaced
> hand-made lists and forms with ready-made Bubbles and Huh parts. It is kept for reference.

## Shipped in 1.0.0-beta8

This version moved the screens to ready-made parts:

- the file list uses a Bubbles tree
- the help screen can be scrolled
- the link, lint and heading lists are tables with a detail area
- both theme lists can be searched
- the settings screen uses Huh forms and shared yes/no questions, with sliders for colours
- tables in documents and `--help` are drawn with Lip Gloss

See the [keys](../usage.md) and [settings](../configuration.md) pages.

## What you can change on screen

| Part | What you can do | Tests |
|------|-----------------|-------|
| Theme and colours | change name, base theme, styles and colours, and choose to use the theme | [settings](../../internal/ui/settings_test.go) |
| Layout and history | side width, text width, start position, copy message, remember position | [settings](../../internal/ui/settings_test.go), [layout](../../internal/ui/layout_test.go) |
| Keys | press a new key for an action; the settings file allows a list of keys | [settings](../../internal/ui/settings_test.go), [key options](../configuration.md#key-bindings) |
| Reader and popups | move between parts, full width, search, pick links and lint results, keep a theme, edit | [reader](../../internal/ui/ui_test.go), [lint](../../internal/ui/lintui_test.go), [editor](../../internal/ui/editor_test.go) |
| Settings preview | switch form and preview on small screens, show fewer colours, preview popups | [settings](../../internal/ui/settings_test.go) |

Later ideas, such as moving or resizing parts of the screen, are in the
[first-release checklist](../superpowers/plans/2026-11-27-first-live-reader.md).

## Choices made

The plan below was written for version beta7. Two things stayed as they were:

- Tables remember where each row is, so a mouse click can tell a result from a title.
- The document is still drawn by mcat's own code, because it must handle code blocks, diagrams, search,
  links and text selection together.

After the change, the link list took 2.16 ms per screen (before: 9.01 ms). Help took 4.57 ms (before:
3.81 ms). These are single runs, so they are only a rough guide. Tests covered theme search and undo,
copying links, search messages, small screens, input checks and sizes 40×12, 80×24 and 120×40.

## The original plan

Start with the link, lint and heading lists, as one clickable table with details for the selected row.
Then use the same design for help, the theme list and settings.

The plan was made by reading the code and the libraries: Lip Gloss 2.1.1, Bubbles 2.2.2, Bubble Tea
2.2.0 and Huh 2.0.3. A smaller AI model (GPT-6 Luna) made its own list of screens as a second check.

### Problems found

- Drawing and mouse clicks each worked out the row positions on their own, so they could disagree.
- The table part hides its scroll position, so mcat must keep track of it.
- Search runs in the background, so it needs a "searching" state before it says "no matches".
- The settings screen already has a live preview and drafts. New forms must fit into it.

Speed before the change, per screen: plain reading 1.56 ms, search 2.04 ms, help 3.81 ms, links 9.01 ms,
theme list 2.65 ms.

### Order of work

1. **Lists with details.** Links first, then lint and headings. Test mouse and keyboard at every size.
2. **Feedback and help.** Show that search is busy. Make help scrollable.
3. **File and theme lists.** Use a tree for files and one searchable list for themes.
4. **Settings.** Move the form fields one step at a time and add a colour sample.
5. **Documents and command line.** Try Lip Gloss tables and compare the results with the old ones.

### How each step was checked

Test the keyboard, changed keys, mouse, paste, `esc` and resizing, at small and large sizes, with dark,
light and few colours. Include long paths, two headings with the same name, wide characters and empty
lists. Run tests and speed tests before the next step.

### Libraries considered

The plan also had a long table of decisions for each screen, and lists of every part of Bubbles, Lip
Gloss and Bubble Tea as possible choices. Those tables are left out here. You can read them in the Git history of this file.
