# Events

Every user action is a message. Up: [overview](../overview.md) · Next: [storage](storage.md)

## Message types

| Message | Source | Handled by |
|---------|--------|-----------|
| `WindowSizeMsg` | terminal resize | layout, reload |
| `KeyMsg` | keyboard | `key()` |
| `MouseMsg` | mouse | `mouse()` |

## Keyboard flow

```mermaid
sequenceDiagram
  participant T as Terminal
  participant P as Program
  participant M as Model
  T->>P: key "]"
  P->>M: Update(KeyMsg)
  M->>M: stepLink(+1)
  M-->>P: nil cmd
  P->>M: View()
  M-->>T: frame
```

## Retry loop

```mermaid
sequenceDiagram
  participant UI
  participant FS as Filesystem
  UI->>FS: read file
  FS-->>UI: error
  UI->>UI: show message
  UI->>FS: read previous file
  FS-->>UI: bytes
```

## Mouse states

```mermaid
graph LR
  Idle -->|press| Pressed
  Pressed -->|motion| Dragging
  Dragging -->|release| Copied
  Pressed -->|release| Idle
  Copied --> Idle
```

```go
switch {
case e.Action == tea.MouseActionPress:
	m.selA, m.selB, m.selecting = at, at, true
case e.Action == tea.MouseActionMotion && m.selecting:
	m.selB = at
case e.Action == tea.MouseActionRelease && m.selecting:
	copyText(m.doc.text(m.selA, m.selB))
}
```
