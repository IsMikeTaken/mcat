#!/usr/bin/env python3
"""Try a release archive as a user would: check it, unpack it, and run the program on this computer.

On Linux and macOS it also opens a file in a terminal and quits. Windows has no pty module, so there the
checks stop at the commands that print something.
"""

import argparse
import hashlib
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import time
import zipfile

TEXT = "McatSmoke94726"
EXPECTED = ["CHANGELOG.md", "LICENSE", "README.md"]
# What mcat asks the terminal when it starts, and what a dark terminal answers.
ANSWERS = {
    b"\x1b]11;?": b"\x1b]11;rgb:1c1c/1c1c/1c1c\x1b\\",
    b"\x1b[6n": b"\x1b[1;1R",
    b"\x1b[c": b"\x1b[?62;22c",
}


def check_sum(archive):
    """The archive must be in checksums.txt with its own SHA-256."""
    lines = archive.with_name("checksums.txt").read_text(encoding="utf-8").splitlines()
    sums = {name: digest for digest, name in (line.split() for line in lines)}
    if sums.get(archive.name) != hashlib.sha256(archive.read_bytes()).hexdigest():
        raise ValueError("the checksum does not match")


def unpack(archive, folder, program):
    if archive.suffix == ".zip":
        with zipfile.ZipFile(archive) as bundle:
            names = bundle.namelist()
            bundle.extractall(folder)
    else:
        with tarfile.open(archive, "r:gz") as bundle:
            names = bundle.getnames()
            bundle.extractall(folder, filter="data")
    if sorted(names) != sorted([*EXPECTED, program]):
        raise ValueError(f"unexpected files in the archive: {names}")
    return folder / program


def run(binary, *args, env, **options):
    return subprocess.run([binary, *args], env=env, timeout=20, check=True, encoding="utf-8",
                          stdout=subprocess.PIPE, **options).stdout


def open_and_quit(binary, sample, env, timeout=15):
    """Open sample in a terminal of 100 x 32, wait for its text, press q and expect a clean exit."""
    import fcntl
    import pty
    import select
    import struct
    import termios

    terminal, inside = pty.openpty()
    fcntl.ioctl(inside, termios.TIOCSWINSZ, struct.pack("HHHH", 32, 100, 0, 0))

    def own_terminal():
        os.setsid()
        fcntl.ioctl(0, termios.TIOCSCTTY, 0)

    viewer = subprocess.Popen([binary, sample], env=env, stdin=inside, stdout=inside, stderr=inside,
                              preexec_fn=own_terminal)
    os.close(inside)
    output, answered, quitting = b"", dict.fromkeys(ANSWERS, 0), False
    deadline = time.monotonic() + timeout
    try:
        while viewer.poll() is None:
            if time.monotonic() > deadline:
                raise RuntimeError(f"no {'exit after q' if quitting else 'text on the screen'}: {output[-800:]!r}")
            if not select.select([terminal], [], [], 0.1)[0]:
                continue
            try:
                output += os.read(terminal, 65536)
            except OSError:  # Linux reports a closed terminal as an error
                time.sleep(0.05)
                continue
            for question, answer in ANSWERS.items():
                while answered[question] < output.count(question):
                    os.write(terminal, answer)
                    answered[question] += 1
            if not quitting and TEXT.encode() in output:
                os.write(terminal, b"q")
                quitting = True
        if not quitting or viewer.returncode:
            raise RuntimeError(f"the viewer stopped with {viewer.returncode}: {output[-800:]!r}")
    finally:
        if viewer.poll() is None:
            viewer.kill()
            viewer.wait()
        os.close(terminal)


def check(archive):
    check_sum(archive)
    windows = archive.suffix == ".zip"
    with tempfile.TemporaryDirectory(prefix="mcat-smoke-") as tmp:
        work = Path(tmp)
        binary = unpack(archive, work, "mcat.exe" if windows else "mcat")
        # A home and a PATH of its own: nothing of this computer is read or needed.
        env = {"PATH": "", "HOME": tmp, "XDG_CONFIG_HOME": tmp, "AppData": tmp, "TERM": "xterm-256color",
               "COLORTERM": "truecolor", "LANG": "C.UTF-8", "SystemRoot": os.environ.get("SystemRoot", "")}
        version = run(binary, "--version", env=env)
        if version.split()[1] not in archive.name:
            raise ValueError(f"{archive.name} holds {version!r}")
        if "--config" not in run(binary, "--help", env=env):
            raise ValueError("--help does not name --config")
        sample = work / "sample.md"
        sample.write_text(f"# Smoke test\n\n{TEXT}\n", encoding="utf-8")
        if TEXT not in run(binary, "render", sample, env=env):
            raise ValueError("render does not print the file")
        if TEXT not in run(binary, "render", "-", env=env, input=TEXT):
            raise ValueError("render does not read standard input")
        if not windows:
            open_and_quit(binary, sample, env)
        print(f"{archive.name}: {version.strip()} works")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path, help="an archive beside its checksums.txt")
    try:
        check(parser.parse_args().archive.resolve())
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as problem:
        sys.exit(f"smoke test failed: {problem}")


if __name__ == "__main__":
    main()
