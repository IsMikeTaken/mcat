# Sample document

See how each theme renders *emphasis*, **bold text**, `inline code`, a
[link to the Mermaid notes](notes.md) and ~~struck text~~.

## Lists and tasks

- Headings, paragraphs and lists
  - nested items
- [x] a finished task
- [ ] an open task

1. First step
2. Second step

> mcat renders Markdown in the terminal, with Files and Contents alongside the document.

## A table

| Setting         | Type   | Default |
|:----------------|:-------|--------:|
| `sidebar_width` | number |      24 |
| `max_width`     | number |      88 |
| `focus`         | text   |   files |

### Code

With this block on screen, press `y` to copy its source.

```go
// readingWidth chooses how many columns to render.
func readingWidth(available, limit int) int {
    if limit == 0 {
        return available
    }
    return min(available, limit)
}
```

#### A diagram

```mermaid
graph LR
  Files --> Render --> Screen
```

---

Search finds every *render* on the page. The current match stands out from the others.

## Try the reader

- Open `mcat sample/` and press `1` to preview files with the arrow keys.
- Press `2` and `/`, then type `table` to filter Contents. Press `#` to jump to a heading when
  only the document is visible.
- Press `o` to inspect links. Press `y` to copy a destination or `enter` to follow it. Try the
  [MDX overview](overview.mdx) or the [plain-text record](record.txt), then press `backspace` to return.
- Press `3` and `/`, then find `render` to see the current match and the other highlights.
