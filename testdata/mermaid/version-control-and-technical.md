# Version control & technical

Up: [gallery](index.md)

## Git graph

Branches, commits, merges and tags (`gitGraph`).

```mermaid
gitGraph
  commit id: "viewer"
  commit id: "go rewrite"
  branch themes
  checkout themes
  commit id: "palette"
  commit id: "picker"
  checkout main
  branch tree
  commit id: "folder tree"
  checkout main
  merge themes tag: "v0.3.0"
  merge tree
  commit id: "gallery"
```

## Packet diagram

Bit layout of a network packet (`packet-beta`).

```mermaid
packet-beta
  title UDP header
  0-15: "Source port"
  16-31: "Destination port"
  32-47: "Length"
  48-63: "Checksum"
  64-95: "Data (variable length)"
```
