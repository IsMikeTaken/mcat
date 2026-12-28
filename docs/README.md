# mcat documentation

mcat is a reader for Markdown, code, data and documents in your terminal.

## For users

| Page | Read it to |
|------|------------|
| [Getting started](guides/getting-started.md) | install mcat and open your first file |
| [Usage](usage.md) | learn the screens, keys, mouse, links, search, lint and editor |
| [Configuration](configuration.md) | change themes, keys and layout |

## For developers

| Page | Read it to |
|------|------------|
| [Architecture](architecture.md) | see how the code is organised |
| [Development](development.md) | build, test and extend mcat |
| [Performance](performance.md) | see how fast mcat is and how to measure it |
| [ADR 0001](architecture/adr/0001-repository-structure.md) | why the repository first looked the way it did |
| [ADR 0002](architecture/adr/0002-layered-layout.md) | why the code is now split into layers |

An ADR (architecture decision record) is a short note about one design decision.

## History and plans

These pages are records from earlier work. They do not describe the current code.

| Page | What it is |
|------|------------|
| [Code audit](history/audit.md) | a full code check from October 2026 |
| [Variants](history/variants.md) | the two older builds, before mcat |
| [UI plan](history/tui-redesign-plan.md) | the plan for the current user interface |
| [UI examples](history/bubble-tea-examples.html) | a gallery of examples used for that plan |
| [First-release checklist](superpowers/plans/2026-11-27-first-live-reader.md) | a checklist of planned features from the `first-live-reader` branch; version 0.2.0 builds many of them again |

The [project README](../README.md) has screenshots and install steps. You can also read these pages in
mcat itself:

```sh
mcat docs
```
