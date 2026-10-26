# Sample document

This page shows **everything** mark2 draws, so you can judge a theme at a glance: *emphasis*,
`inline code`, a [link to the notes](notes.md) and ~~struck text~~.

## Lists and tasks

- Headings, paragraphs and lists
  - nested items
- [x] a finished task
- [ ] an open task

1. First step
2. Second step

> A quote: mark renders markdown in the terminal, with a sidebar of files and contents.

## A table

| Setting         | Type   | Default |
|:----------------|:-------|--------:|
| `sidebar_width` | number |      24 |
| `max_width`     | number |      88 |
| `focus`         | text   |   files |

### Code

```go
// render draws a document at a width.
func render(md string, width int) (string, error) {
	if width < 40 {
		return "", fmt.Errorf("too narrow: %d", width)
	}
	return glamour.Render(md, "dark")
}
```

#### A diagram

```mermaid
graph LR
  Files --> Render --> Screen
```

---

Search finds every *render* on the page; the current match stands out from the others.
