# Project Docs

Welcome to the **mcat** smoke-test documentation. Every file here exercises a different part of the renderer:
nesting, cross-file links, anchors, diagrams, code, tables and plain old prose.

> [!NOTE]
> Start with [Getting started](guide/getting-started.md), then read the
> [architecture overview](guide/architecture/overview.md#components).

## Map of the docs

```mermaid
graph TD
  Index --> Guide
  Index --> Reference
  Index --> EdgeCases
  Guide --> Architecture
  Architecture --> DataFlow
  DataFlow --> Events
  DataFlow --> Storage
  Reference --> API
  Reference --> CLI
```

## Sections

| Section | Files | What it tests |
|:--------|:-----:|--------------:|
| [Guide](guide/getting-started.md) | 4 | prose, lists, quotes |
| [Architecture](guide/architecture/overview.md) | 4 | **mermaid** of every kind |
| [Reference](reference/api.md) | 6 | tables, `code`, long lines |
| [Edge cases](edge-cases/unicode.md) | 5 | unicode, broken input, size |
| [Mermaid gallery](mermaid/index.md) | 6 | every mermaid diagram type |

## Every link style

- Relative file: [configuration](guide/configuration.md)
- File plus anchor: [CLI flags](reference/cli.md#flags)
- Anchor in this file: [back to the map](#map-of-the-docs)
- Encoded path: [glossary with caps extension](reference/glossary.MD)
- `.markdown` file: [the old readme](README.markdown)
- Plain text: [notes](reference/notes.txt)
- Reference style: [the keybindings][keys] and [storage][]
- Missing: [does not exist](guide/missing.md), [missing anchor](#nowhere)
- Unsupported type: [the spec PDF](reference/spec.pdf)
- External: <https://github.com>, [Go](https://go.dev "The Go site"), mailto:docs@example.com

[keys]: reference/keybindings.md
[storage]: guide/architecture/data-flow/storage.md

---

*Last updated: 2026-10-13* · ~~Draft~~ · Final
