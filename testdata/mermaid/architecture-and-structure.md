# Architecture & structure

Up: [gallery](index.md)

## Class diagram

Types, fields, methods and how they relate (`classDiagram`).

```mermaid
classDiagram
  class Model {
    +doc Doc
    +focus pane
    +Update(msg) Model
    +View() string
  }
  class Doc {
    +lines []string
    +headings []Heading
    +find(q string) []Span
  }
  class Heading {
    +level int
    +title string
  }
  Model --> Doc : shows
  Doc "1" *-- "many" Heading : contains
```

## Entity relationship diagram

Database entities and their relationships (`erDiagram`).

```mermaid
erDiagram
  AUTHOR ||--o{ DOCUMENT : writes
  DOCUMENT ||--|{ SECTION : contains
  DOCUMENT }o--o{ TAG : tagged
```

## C4 diagram

Software architecture at the context level (`C4Context`).

```mermaid
C4Context
  title System context for mark
  Person(dev, "Developer", "Reads and edits docs")
  System(mark, "mark", "Terminal markdown viewer")
  System_Ext(editor, "Editor", "$EDITOR, e.g. vim")
  System_Ext(fs, "File system", "Markdown files")
  Rel(dev, mark, "Reads docs with")
  Rel(mark, fs, "Reads files from")
  Rel(mark, editor, "Opens files in")
```

## Requirement diagram

Requirements and what satisfies or verifies them (`requirementDiagram`).

```mermaid
requirementDiagram
  requirement fast_render {
    id: 1
    text: Drawing a screen takes under 16 ms
    risk: medium
    verifymethod: test
  }
  functionalRequirement offline {
    id: 2
    text: Works without network access
    risk: low
    verifymethod: inspection
  }
  element benchmark {
    type: test
  }
  element binary {
    type: executable
  }
  benchmark - verifies -> fast_render
  binary - satisfies -> offline
```

## Use case diagram

Actors and the use cases they take part in. Mermaid has no use case keyword, so this is a flowchart.

```mermaid
flowchart LR
  Reader([Reader]) --> Browse[Browse files]
  Reader --> Search[Search a document]
  Reader --> Follow[Follow links]
  Writer([Writer]) --> Edit[Edit in $EDITOR]
  Writer --> Theme[Switch theme]
```
