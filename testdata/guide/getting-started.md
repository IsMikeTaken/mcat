# Getting started

Install, run, done. This page is deliberately friendly and simple.

## Install

1. Install Go 1.22 or newer.
2. Build it:

   ```bash
   git clone https://example.com/mcat.git
   cd mcat && go build -o mcat .
   ```

3. Put it on your `PATH`:
   ```bash
   install -m 755 mcat ~/.local/bin/
   ```

## First run

```bash
mcat            # browse the current directory
mcat docs/      # browse a directory
mcat notes.md   # open one file
```

> **Tip:** press `ctrl+f` to search, and `]` to jump between links.
>
> > Nested quote: you can also ctrl+click any link.

## Next steps

- [ ] Read the [configuration guide](configuration.md)
- [ ] Skim the [architecture](architecture/overview.md)
- [x] Install mcat
- [ ] Check [troubleshooting](troubleshooting.md#mcat-shows-a-blank-screen) if something breaks

Back [home](../index.md).
