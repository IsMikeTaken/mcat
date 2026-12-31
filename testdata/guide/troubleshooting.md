# Troubleshooting

## mcat shows a blank screen

Your terminal may be too small. mcat needs at least a few rows for the panes.

```console
$ stty size
24 80
```

## Mouse does not work

Some terminals capture the mouse for their own selection. Try holding `shift`, or check that
mouse reporting is enabled.

## Ctrl+click opens my browser instead

Your terminal treats ctrl+click as "open URL". Use `]` and `enter` instead.

## FAQ

### Why is the heading repeated?

This section intentionally has a duplicate heading below, to test anchors.

### Why is the heading repeated?

Duplicate headings get the same slug; mcat jumps to the first one.

### What about <details>?

<details>
<summary>Click to expand (HTML is shown, not interactive)</summary>

Hidden content inside an HTML details block.

</details>

### Error codes

| Code | Meaning | Fix |
|-----:|---------|-----|
| 1 | no markdown files found | pass a directory that contains `.md` files |
| 1 | not a markdown file | only `.md`, `.markdown` and `.txt` are supported |
| 2 | terminal error | check `$TERM` |

Back to [getting started](getting-started.md#install).
