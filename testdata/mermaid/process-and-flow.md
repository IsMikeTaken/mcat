# Process & flow

Up: [gallery](index.md)

## Flowchart

Steps, workflows and decisions (`flowchart` or `graph`).

```mermaid
flowchart TD
  Start[Open a file] --> Kind{Markdown?}
  Kind -->|yes| Render[Render with glamour]
  Kind -->|no| Plain[Show as plain text]
  Render --> Show[Show in the document pane]
  Plain --> Show
```

## Sequence diagram

Messages between components over time (`sequenceDiagram`).

```mermaid
sequenceDiagram
  participant U as User
  participant M as mcat
  participant E as Editor
  U->>M: press e
  M->>E: open file
  E-->>M: exit
  M->>M: reload file
  M-->>U: updated page
```

## State diagram

States and the events that move between them (`stateDiagram-v2`).

```mermaid
stateDiagram-v2
  [*] --> Reading
  Reading --> Finding : ctrl+f
  Finding --> Reading : esc
  Reading --> Picking : t
  Picking --> Reading : enter / esc
  Reading --> Editing : e
  Editing --> Reading : editor exits
  Reading --> [*] : q
```

## User journey

A user's steps with a satisfaction score per task (`journey`).

```mermaid
journey
  title Reading project docs with mcat
  section Find
    Open the docs folder: 5: Developer
    Expand the guide folder: 4: Developer
  section Read
    Follow a link: 5: Developer
    Search for a term: 4: Developer
  section Fix
    Spot a typo: 2: Developer
    Edit and reload: 5: Developer
```

## Agentflow

An agentic workflow: a planner, tools and a review loop. Mermaid has no agentflow keyword, so this is a flowchart.

```mermaid
flowchart LR
  Task[User task] --> Plan[Planner agent]
  Plan --> Search[Search tool]
  Plan --> Code[Code tool]
  Search --> Draft[Draft answer]
  Code --> Draft
  Draft --> Review{Reviewer agent}
  Review -->|needs work| Plan
  Review -->|approved| Done[Final answer]
```
