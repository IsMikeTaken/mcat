# Getting started

This guide helps you install mcat and open your first file.

## Option 1: download a release

1. Open [GitHub Releases](https://github.com/IsMikeTaken/mcat/releases).
2. Download the archive for your system. There are builds for Linux and Windows (`amd64`, `arm64`).
3. Unpack it and run the program:

```sh
tar xzf mcat_0.1.0_linux_amd64.tar.gz
./mcat README.md
```

The file `checksums.txt` lets you check that your download is complete and unchanged:

```sh
sha256sum -c --ignore-missing checksums.txt
```

## Option 2: build from source

This works on Linux, macOS and Windows. You need Go `1.27.5` or newer.

```sh
go install .          # installs mcat into your Go bin folder
go build -o mcat .    # or: builds the program in this folder
```

## First use

```sh
mcat                # read the current folder
mcat docs/          # read a folder
mcat README.md      # read one file
mcat --config       # change settings and colours
```

Useful first keys:

- `?` shows all keys.
- `t` changes the colours.
- `q` quits.

![mcat showing a folder with its file list, headings and document](../images/viewer.png)

## Next steps

- [Usage](../usage.md) explains every screen and key.
- [Configuration](../configuration.md) explains how to make mcat your own.
