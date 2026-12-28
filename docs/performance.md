# Performance

mcat formats documents, searches text and checks links in the background. You can keep reading while it
works.

The document cache keeps up to eight files, within about 32 MiB. A file larger than that is shown but
not cached. Diagrams have their own cache.

## Everyday speed

Times for version `0.1.1`, measured on 2026-12-28 with Go 1.27.5 on an Intel Core i9-12900H. Smaller
is better. Your computer will give other numbers. Version `0.2.0` was compared with it on the same
computer: starting, drawing, scrolling and opening Markdown differ by 6% or less.

| Action | Time |
|--------|------|
| Start and show the first screen | 4.4 ms |
| Scroll one step | 0.72 ms |
| Draw the screen | 0.51 ms |
| Draw the screen with search matches | 1.0 ms |
| Draw the screen with help open | 1.1 ms |
| Change theme | 5.8 ms |
| Go back to the previous file | 2.4 ms |

These are the middle values of five runs.

One millisecond (ms) is one thousandth of a second.

## Large workloads

These older results compare an earlier version of search and lint with the improved one. They were
measured with Go 1.27.4 on the same type of processor. They show the middle value of five runs.

| Workload | Before | After |
|----------|--------|-------|
| Count a common letter in a 3 MiB document | 5.93 s, 83.72 MiB used | 10.02 ms, 4.16 MiB used |
| Check 100 heading links into an 86 KB guide | 4.01 s, 134.14 MiB used | 27.28 ms, 1.73 MiB used |
| Keep eight different 3 MiB documents | 95.2 MiB kept | 23.8 MiB kept (two files) |

With its first set of libraries, the second older build needed 1.50 s for the search and 646 ms for
lint. See the [October audit](history/audit.md) for more.

## Limits and caching

- Markdown over 2 MiB opens as plain text. Press `R` to format it.
- Files over 16 MiB are not opened. Lint also limits how much it reads from linked files.
- A file with a zero byte in the first 1 KiB is treated as binary: mcat shows only its details.
- After a theme or size change, mcat formats the file once, after the last change.
- mcat loads files early only when it is not busy. Old searches and lint runs are cancelled.

## Reproduce the measurements

```sh
go test -p 1 -run '^$' -bench 'FindLarge|LintRepeatedTargets' -benchmem -count=5 ./internal/doc
go test -p 1 -run '^$' -bench 'Open|Glamour|Stages' -benchmem ./internal/doc
go test -run '^$' -bench 'Startup|View|Scroll|Find|ThemeStep|Navigate' -benchmem ./internal/ui
```

Compare results with `benchstat`, on the same computer, with the same Go version and files. Close other
heavy programs first.
