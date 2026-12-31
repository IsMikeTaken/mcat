# Configuration

mcat has **no config file** today, but this page pretends it does, to test tables and config syntaxes.

## Options

| Option | Type | Default | Description |
|--------|------|---------|-------------|
| `theme` | string | `dark` | Glamour style used for rendering. One of `dark`, `light`, `notty`, `ascii`. |
| `sidebar` | bool | `true` | Show the files and contents panes when the terminal is wide enough. |
| `sidebar_width` | int | `34` | Width of the sidebar in cells, borders included. |
| `wrap` | int | `0` | Wrap width; `0` means the width of the document pane. |
| `mermaid.ascii` | bool | `false` | Draw diagrams with plain ASCII instead of box characters. |
| `ignore` | list | `[".git", "node_modules", "vendor"]` | Folders skipped when listing files. |

## Example files

### YAML

```yaml
theme: dark
sidebar: true
sidebar_width: 34
mermaid:
  ascii: false
ignore:
  - .git
  - node_modules
  - vendor # dependency folders are huge
```

### TOML

```toml
theme = "dark"
sidebar = true

[mermaid]
ascii = false

[[bookmarks]]
name = "API"
path = "reference/api.md#endpoints"
```

### JSON

```json
{
  "theme": "dark",
  "sidebar": { "enabled": true, "width": 34 },
  "bookmarks": [{ "name": "API", "path": "reference/api.md#endpoints" }]
}
```

### Environment variables

```dotenv
MARK_THEME=dark
MARK_SIDEBAR=false
```

## Precedence

1. Command line flags
   1. Explicit flags win
   2. Then flags from `MARK_FLAGS`
2. Environment variables
3. The config file
   - `$XDG_CONFIG_HOME/mcat/config.yaml`
   - `~/.config/mcat/config.yaml`
4. Built-in defaults

> **Warning**
> Unknown keys are ignored silently. Double-check spelling against the [options table](#options).

See also: [CLI reference](../reference/cli.md), [troubleshooting](troubleshooting.md).
