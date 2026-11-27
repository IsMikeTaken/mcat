# Mermaid notes

The [sample document](guide.md#a-diagram) shows a flowchart. Here are two more diagrams and a
source fallback.

## Sequence diagram

```mermaid
sequenceDiagram
  participant Reader
  participant Index
  Reader->>Index: Find a heading
  Index-->>Reader: Return its location
```

## Entity relationship diagram

```mermaid
erDiagram
  DOCUMENT ||--o{ HEADING : contains
```

## Pie chart source

This diagram appears in a box labelled `mermaid · pie`. Press `y` with the block on screen to copy
the source.

```mermaid
pie title Reading time
  "Guide" : 3
  "Notes" : 2
```
