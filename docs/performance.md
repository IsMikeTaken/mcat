# Performance

mcat renders documents, finds text, and checks Markdown links in background jobs.
The current document stays visible while that work runs. Search keeps counts by row
and calculates highlight spans for visible rows. A lint run reads a linked Markdown
file once when it needs to check its headings.

The document cache keeps up to eight renders within an estimated 32 MiB budget.
mcat displays a render that exceeds the entire budget without caching it. Diagram
drawings have a separate cache.

## Measured workloads

These medians come from five samples on Linux x86-64 with Go 1.27.4 on an
Intel Core i9-12900H. The comparison uses the old search and lint implementations
built against the same updated dependencies. CPU load varied between runs. Times
measure document-package operations. Allocated bytes count all allocations during
the operation, and retained heap measures live memory after garbage collection.

| Workload | Before | mcat |
| --- | --- | --- |
| Count matches for a common letter in a 3 MiB document | 5.93 s, 83.72 MiB allocated | 10.02 ms, 4.16 MiB allocated |
| Check 100 anchor links into one 86 KB guide | 4.01 s, 134.14 MiB allocated | 27.28 ms, 1.73 MiB allocated |
| Cache eight distinct 3 MiB documents | 95.2 MiB retained | 23.8 MiB retained, two entries |

The original Mark2 dependencies yielded medians of 1.50 s for the same Find
workload and 646 ms for lint. For earlier measurements and their context, see
the [October audit](audit.md).

## Limits and caching

- Markdown over 2 MiB opens as wrapped plain text. Use `R` to request Markdown rendering.
- The viewer refuses files over 16 MiB. Lint also limits reads of the source and linked Markdown files.
- Files with a NUL byte in the first 1 KiB are refused as binary.
- A theme change or resize schedules one render after the latest event. An existing render at that width and theme can be reused.
- Prefetch uses idle render capacity. Stale searches and lint jobs are cancelled when the document changes.

## Reproduce the measurements

```sh
go test -p 1 -run '^$' -bench 'FindLarge|LintRepeatedTargets' -benchmem -count=5 ./internal/doc
go test -p 1 -run '^$' -bench 'Open|Glamour|Stages' -benchmem ./internal/doc
go test -run '^$' -bench 'View|Scroll|Find' -benchmem .
```

Compare results with `benchstat` on the same host, toolchain, and input. Measure
retained heap separately from `-benchmem` when changing the document cache.
