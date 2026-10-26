# Data & analytics

Up: [gallery](index.md)

## Pie chart

Parts of a whole (`pie`).

```mermaid
pie title Where the code lives
  "ui.go" : 690
  "doc.go" : 230
  "codebox.go" : 175
  "config.go" : 160
  "other" : 400
```

## XY chart

Bars and lines on two axes (`xychart-beta`).

```mermaid
xychart-beta
  title "Load time by file (ms)"
  x-axis [index, api, overview, stress]
  y-axis "milliseconds" 0 --> 80
  bar [4, 9, 12, 73]
  line [4, 9, 12, 73]
```

## Quadrant chart

Points on a two-by-two matrix (`quadrantChart`).

```mermaid
quadrantChart
  title Feature priority
  x-axis Low effort --> High effort
  y-axis Low value --> High value
  quadrant-1 Plan
  quadrant-2 Do now
  quadrant-3 Skip
  quadrant-4 Maybe later
  Folder tree: [0.3, 0.8]
  File watching: [0.7, 0.5]
  Image support: [0.9, 0.3]
  Theme picker: [0.2, 0.6]
```

## Sankey diagram

Flow quantities between nodes (`sankey-beta`).

```mermaid
sankey-beta
Markdown,Glamour,70
Markdown,Code boxes,20
Markdown,Mermaid,10
Code boxes,Chroma,20
Mermaid,Drawn,6
Mermaid,Source,4
```
