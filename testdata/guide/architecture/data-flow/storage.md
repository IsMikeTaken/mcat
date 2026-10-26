# Storage

mark stores nothing. This page imagines a bookmark database to test ER diagrams and SQL.
Back to [events](events.md) or [home](../../../index.md).

## Schema

```mermaid
erDiagram
  USER ||--o{ BOOKMARK : saves
  BOOKMARK }o--|| FILE : points_to
  FILE ||--o{ HEADING : contains
  USER {
    int id
    string name
  }
  BOOKMARK {
    int id
    string anchor
  }
```

## Tables

```sql
CREATE TABLE file (
  id        INTEGER PRIMARY KEY,
  path      TEXT NOT NULL UNIQUE,
  mtime     INTEGER NOT NULL
);

CREATE TABLE bookmark (
  id        INTEGER PRIMARY KEY,
  file_id   INTEGER NOT NULL REFERENCES file(id) ON DELETE CASCADE,
  anchor    TEXT,
  created   TEXT DEFAULT (datetime('now'))
);

-- most visited files first
SELECT f.path, count(*) AS visits
FROM bookmark b JOIN file f ON f.id = b.file_id
GROUP BY f.path
ORDER BY visits DESC
LIMIT 10;
```

## Sizes

| Table | Rows (est.) | Row size | Total |
|-------|------------:|---------:|------:|
| file | 10,000 | 120 B | 1.2 MB |
| bookmark | 250 | 64 B | 16 KB |
| heading | 400,000 | 80 B | 32 MB |
