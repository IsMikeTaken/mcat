# Rendering pipeline

How a file on disk becomes styled lines on screen. Up: [overview](overview.md).

## Stages

```mermaid
graph TD
  Read[Read file] --> Sanitise[Strip escape codes]
  Sanitise --> Kind{Markdown?}
  Kind -->|no| Wrap[Hard wrap text]
  Kind -->|yes| Mermaid[Draw mermaid blocks]
  Mermaid --> Glamour[Glamour render]
  Glamour --> Index[Index headings and links]
  Wrap --> Lines[Lines]
  Index --> Lines
```

## Same flow, left to right

```mermaid
flowchart LR
  A[Source] -->|bytes| B(Sanitise)
  B --> C{Type}
  C -->|.md| D[Render]
  C -->|.txt| E[Wrap]
  D --> F[Screen]
  E --> F
```

## Stage details

### 1. Read and sanitise

```go
src := strings.NewReplacer("\x1b", "␛", "\r", "", "\t", "    ").Replace(string(b))
```

Escape bytes are replaced so a file can never drive the terminal.

### 2. Mermaid

Each fenced `mermaid` block becomes a `text` block containing the drawing. If the diagram type is unknown
the source is kept, as in this class diagram:

```mermaid
classDiagram
  class Doc {
    +lines []string
    +find(q string) []span
  }
  class Model
  Model --> Doc
```

And this state diagram:

```mermaid
stateDiagram-v2
  [*] --> Browsing
  Browsing --> Reading : enter
  Reading --> Finding : ctrl+f
  Finding --> Reading : esc
  Reading --> [*] : q
```

And a gantt chart:

```mermaid
gantt
  title Release plan
  dateFormat YYYY-MM-DD
  section Build
  Viewer      :done, 2026-10-01, 7d
  Links       :active, 2026-10-08, 5d
  section Ship
  Publish     :2026-10-20, 2d
```

### 3. Glamour

| Element | Rendered as |
|---------|-------------|
| `# H1` | bold banner |
| `## H2` | `## ` prefix |
| `` `code` `` | padded inline code |
| `[text](url)` | text followed by the URL |

### 4. Index

Headings are matched to rendered lines **in document order**, so a repeated word in prose before a heading
can't steal its position. Links are found the same way, including link text that wraps over two lines,
like this deliberately long link: [a link whose text is long enough that it will most likely wrap onto a second line in a narrow pane](#stages).
