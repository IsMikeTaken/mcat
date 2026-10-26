# API reference

Back to [index](../index.md) · [changelog](changelog.md) · [CLI](cli.md)

## Endpoints

| Method | Path | Description | Auth |
|:------:|------|-------------|:----:|
| `GET` | `/docs` | list documents | — |
| `GET` | `/docs/{id}` | fetch one document | — |
| `POST` | `/docs` | create a document | ✓ |
| `PATCH` | `/docs/{id}` | update title or body | ✓ |
| `DELETE` | `/docs/{id}` | delete a document | ✓ |
| `GET` | `/docs/{id}/headings?depth=3&format=json` | table of contents for one document, with a long path to test wrapping | — |

## Request lifecycle

```mermaid
sequenceDiagram
  participant C as Client
  participant G as Gateway
  participant S as Service
  participant DB
  C->>G: POST /docs
  G->>G: check token
  G->>S: create(doc)
  S->>DB: INSERT
  DB-->>S: id
  S-->>G: 201 Created
  G-->>C: {"id": 42}
```

## Examples

### Go

```go
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type Doc struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Tags  []string `json:"tags,omitempty"`
}

func main() {
	resp, err := http.Get("https://example.com/docs/42")
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	var d Doc
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
		panic(err)
	}
	fmt.Printf("%s: %s\n", d.ID, d.Title)
}
```

### Python

```python
from dataclasses import dataclass
import httpx

@dataclass
class Doc:
    id: str
    title: str
    tags: list[str] | None = None

async def fetch(client: httpx.AsyncClient, doc_id: str) -> Doc:
    """Fetch one document."""
    r = await client.get(f"https://example.com/docs/{doc_id}")
    r.raise_for_status()
    return Doc(**r.json())
```

### TypeScript

```typescript
interface Doc { id: string; title: string; tags?: string[] }

export async function fetchDoc(id: string): Promise<Doc> {
  const res = await fetch(`https://example.com/docs/${encodeURIComponent(id)}`);
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return (await res.json()) as Doc;
}
```

### Rust

```rust
#[derive(serde::Deserialize, Debug)]
struct Doc { id: String, title: String }

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let doc: Doc = reqwest::blocking::get("https://example.com/docs/42")?.json()?;
    println!("{doc:?}");
    Ok(())
}
```

### Shell

```bash
curl -s -H "Authorization: Bearer $TOKEN" https://example.com/docs \
  | jq -r '.[] | "\(.id)\t\(.title)"' \
  | sort -k2
```

### Response

```json
{
  "id": "42",
  "title": "Answer",
  "tags": ["a", "b"],
  "headings": [{ "level": 1, "title": "Answer", "anchor": "answer" }]
}
```

### Diff

```diff
- "title": "Draft"
+ "title": "Answer"
```

## Errors

> **Warning**
> Errors are returned as JSON with a `code` and `message`.

| Status | Code | Meaning |
|-------:|------|---------|
| 400 | `bad_request` | malformed JSON or missing field |
| 401 | `unauthorized` | missing or expired token |
| 404 | `not_found` | no document with that id |
| 409 | `conflict` | the title is already taken |
| 500 | `internal` | something broke; retry with backoff |

A code line wider than any pane, to test truncation:

```text
0123456789 0123456789 0123456789 0123456789 0123456789 0123456789 0123456789 0123456789 0123456789 0123456789 0123456789 0123456789 END
```
