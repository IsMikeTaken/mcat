# Getting started

Install, run, done. This page is deliberately friendly and simple.

## Install

1. Install Go 1.22 or newer.
2. Build it:

   ```bash
   git clone https://example.com/mark.git
   cd mark && go build -o mark .
   ```

3. Put it on your `PATH`:
   ```bash
   install -m 755 mark ~/.local/bin/
   ```

## First run

```bash
mark            # browse the current directory
mark docs/      # browse a directory
mark notes.md   # open one file
```

> **Tip:** press `ctrl+f` to search, and `]` to jump between links.
>
> > Nested quote: you can also ctrl+click any link.

## Next steps

- [ ] Read the [configuration guide](configuration.md)
- [ ] Skim the [architecture](architecture/overview.md)
- [x] Install mark
- [ ] Check [troubleshooting](troubleshooting.md#mark-shows-a-blank-screen) if something breaks

Back [home](../index.md).
