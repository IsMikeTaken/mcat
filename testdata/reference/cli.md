# CLI reference

```text
usage: mcat [file.md | directory]
```

## Arguments

| Argument | Behaviour |
|----------|-----------|
| *(none)* | browse the current directory |
| `dir/` | browse that directory (subfolders included, hidden ones skipped) |
| `file.md` / `file.markdown` | open that file, rendered |
| `file.txt` | open that file as plain text |
| anything else | print an error and exit with status 1 |

## Flags

mcat has no flags yet. These are **planned**:

| Flag | Short | Default | Description |
|------|:-----:|---------|-------------|
| `--theme` | `-t` | `dark` | rendering style |
| `--no-sidebar` | | `false` | start with the sidebar hidden |
| `--width` | `-w` | `0` | wrap width, `0` = pane width |
| `--version` | `-v` | | print the version and exit |

## Exit codes

1. `0` — quit normally
2. `1` — bad argument or nothing to show
3. `2` — terminal error

See [keybindings](keybindings.md) for everything you can press once it is running.
