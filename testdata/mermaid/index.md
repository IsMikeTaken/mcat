# Mermaid gallery

Every mermaid diagram type, grouped by what it's for. Back to [the docs index](../index.md).

| Group | File | Types |
|-------|------|-------|
| Process & flow | [process-and-flow.md](process-and-flow.md) | flowchart, sequence, state, user journey, agentflow |
| Architecture & structure | [architecture-and-structure.md](architecture-and-structure.md) | class, ER, C4, requirement, use case |
| Planning & organisation | [planning-and-organisation.md](planning-and-organisation.md) | gantt, mindmap, timeline, kanban |
| Data & analytics | [data-and-analytics.md](data-and-analytics.md) | pie, XY chart, quadrant chart, sankey |
| Version control & technical | [version-control-and-technical.md](version-control-and-technical.md) | git graph, packet |

## What mark draws

mark draws **flowcharts** (`graph` / `flowchart`), **sequence diagrams** and **ER diagrams** as text.
Every other type is shown as its source, labelled with its type in the box border (for example
`mermaid · pie`), so nothing is lost and nothing is drawn wrongly.

```mermaid
graph LR
  Block[mermaid block] --> Kind{type?}
  Kind -->|flowchart, sequence, ER| Drawn[drawn as text]
  Kind -->|anything else| Source[shown as source]
```

Agentflow and use case diagrams have no mermaid keyword of their own; they are written as flowcharts
here, which is also how they are usually drawn in mermaid.
