# Planning & organisation

Up: [gallery](index.md)

## Gantt chart

Schedules, phases and dependencies (`gantt`).

```mermaid
gantt
  title mcat roadmap
  dateFormat YYYY-MM-DD
  section Viewer
    Render markdown      :done, render, 2026-10-01, 3d
    Links and find       :done, links, after render, 4d
  section Polish
    Themes               :active, themes, 2026-10-09, 4d
    Folder tree          :tree, after themes, 3d
  section Release
    Publish on GitHub    :milestone, ship, 2026-10-20, 0d
```

## Mindmap

Ideas in a hierarchy (`mindmap`).

```mermaid
mindmap
  root((mcat))
    Reading
      Markdown
      Plain text
      Mermaid
    Navigation
      Folder tree
      Contents
      Links
    Customising
      Themes
      Keys
      Layout
```

## Timeline

Events in order (`timeline`).

```mermaid
timeline
  title mcat history
  2026-10-12 : Python prototype
             : Rewritten in Go
  2026-10-13 : Code boxes
             : Themes and config
  2026-10-14 : Folder tree
             : Editor integration
```

## Kanban

Tasks on a board by stage (`kanban`).

```mermaid
kanban
  todo[To do]
    filter[File filter in the tree]
    watch[Watch files for changes]
  doing[In progress]
    gallery[Mermaid gallery]
  done[Done]
    themes[Theme picker]
    editor[Open in editor]
```
