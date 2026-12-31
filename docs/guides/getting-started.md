# Getting started

This guide helps you install mcat and read your first file.

## 1. Install mcat

Download the file for your computer from the
[latest release](https://github.com/IsMikeTaken/mcat/releases/latest). `amd64` is for Intel and AMD
processors, and `arm64` is for ARM processors, such as the Apple M series. The examples below use version
`1.0.1`: change the name when you have another file.

### Windows

Open PowerShell in your downloads folder, unpack the file and try it:

```powershell
Expand-Archive mcat_1.0.1_windows_amd64.zip -DestinationPath mcat
.\mcat\mcat.exe --version
```

To start mcat from any folder, move `mcat.exe` to a folder that is in your `PATH`. Use
[Windows Terminal](https://aka.ms/terminal) for the best colours.

### macOS

Open Terminal in your downloads folder, unpack the file and try it:

```sh
tar -xzf mcat_1.0.1_macos_arm64.tar.gz
./mcat --version
```

macOS may say that it cannot check the developer, because the program is not signed by Apple. If you
trust the download, remove that block and try again:

```sh
xattr -d com.apple.quarantine mcat
```

To start mcat from any folder:

```sh
sudo mkdir -p /usr/local/bin
sudo mv mcat /usr/local/bin/
```

### Linux

```sh
tar -xzf mcat_1.0.1_linux_amd64.tar.gz
./mcat --version
```

To start mcat from any folder:

```sh
mkdir -p ~/.local/bin
mv mcat ~/.local/bin/
```

If your system does not find `mcat` after this, `~/.local/bin` is not in your `PATH` yet.

### Check the download

Each release has a file `checksums.txt`. With it you can check that your download is complete and that
nobody changed it. On Linux, put both files in one folder and run:

```sh
sha256sum -c --ignore-missing checksums.txt
```

On macOS use `shasum -a 256 <file>`, and in PowerShell `Get-FileHash <file>`. Compare the result with the
line in `checksums.txt`.

### Build it yourself

With Go `1.27.5` or newer you do not need a download:

```sh
go install github.com/IsMikeTaken/mcat@latest
```

In a copy of the source code, `go install .` does the same. On Linux and macOS, `./install.sh` puts mcat
in `~/.local/bin`, and `./install.sh --uninstall` removes it.

## 2. Read something

Go to a folder with some files, for example a project, and start mcat:

```sh
mcat
```

![mcat showing a folder with its file list, headings and document](../images/viewer.png)

On the left you see the files, and below them the headings of the open file. Try this:

1. Press `↓` a few times. The document changes as you move.
2. Press `enter` on a folder to open it.
3. Press `3` to go to the document, and scroll with `↓` or `space`.
4. Press `/`, type a word and press `enter`. Now `n` goes to the next match.
5. Press `t` and move through the themes. `enter` keeps one, and `esc` goes back.
6. Press `?` to see all keys, and `q` to quit.

You can also open one file, or read what another program prints:

```sh
mcat README.md
git log -p | mcat
```

## 3. Go further

- [Usage](../usage.md) explains every screen, key and command.
- [Configuration](../configuration.md) explains how to make mcat your own.
