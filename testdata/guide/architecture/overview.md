# Architecture overview

The viewer has three parts. See also the [API](../../reference/api.md) and [the flow below](#request-flow).
Deeper dives: [rendering pipeline](rendering-pipeline.md), [events](data-flow/events.md), [storage](data-flow/storage.md).

## Components

```mermaid
graph LR
  CLI --> Loader
  Loader --> Renderer
  Renderer --> UI
  UI --> Loader
```

## Request flow

```mermaid
sequenceDiagram
  participant U as User
  participant UI
  participant D as Doc
  U->>UI: ctrl+click link
  UI->>D: loadDoc(path)
  D-->>UI: rendered lines
  UI-->>U: new page
```

## Data model

```mermaid
erDiagram
  DOC ||--o{ HEADING : has
  DOC ||--o{ LINK : has
  LINK }o--|| DOC : targets
```

## Unsupported diagram falls back to source

```mermaid
pie title Time spent
  "Reading" : 70
  "Writing" : 30
```

## A deliberately very long heading that should wrap when the terminal window is fairly narrow

| Part     | File      | Job                               |
|----------|-----------|-----------------------------------|
| Loader   | `doc.go`  | render markdown, index headings   |
| UI       | `ui.go`   | keys, mouse, drawing              |
| Lists    | `list.go` | files and contents panes          |

### Nested lists

- Level one
  - Level two
    - Level three with `inline code` and *emphasis*
      1. Ordered inside unordered
      2. Second item with a [link to events](data-flow/events.md#retry-loop)
- [x] Done task
- [ ] Open task
