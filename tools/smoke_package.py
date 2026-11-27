#!/usr/bin/env python3
"""Check an unpacked mcat bundle without a Go toolchain in its environment."""

import argparse
import errno
import fcntl
import hashlib
import os
from pathlib import Path
import pty
import select
import signal
import struct
import subprocess
import tarfile
import tempfile
import termios
import time


MARKER = b"McatSmoke94726"
ANSWERS = {
    b"\x1b]11;?": b"\x1b]11;rgb:1c1c/1c1c/1c1c\x1b\\",
    b"\x1b[6n": b"\x1b[1;1R",
    b"\x1b[c": b"\x1b[?62;22c",
}


def viewer_session(binary, sample, env, timeout=8):
    pid, fd = pty.fork()
    if pid == 0:
        try:
            fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", 32, 100, 0, 0))
            os.chdir(sample.parent)
            os.execve(binary, [str(binary), str(sample)], env)
        except OSError as exc:
            os.write(2, str(exc).encode())
            os._exit(127)

    finished, sent_quit = False, False
    output, tail = b"", b""
    deadline = time.monotonic() + timeout
    try:
        while time.monotonic() < deadline:
            ready, _, _ = select.select([fd], [], [], min(0.1, max(0, deadline - time.monotonic())))
            if ready:
                try:
                    data = os.read(fd, 65536)
                except OSError as exc:
                    if exc.errno != errno.EIO:
                        raise
                    data = b""
                if data:
                    chunk = tail + data
                    for query, answer in ANSWERS.items():
                        # Count queries completed by the new bytes only.
                        for _ in range(chunk.count(query) - tail.count(query)):
                            os.write(fd, answer)
                    tail = chunk[-max(map(len, ANSWERS)):]
                    output = (output + data)[-65536:]
                    if not sent_quit and MARKER in output:
                        os.write(fd, b"q")
                        sent_quit = True
                        deadline = time.monotonic() + timeout
            done, status = os.waitpid(pid, os.WNOHANG)
            if done:
                finished = True
                code = os.waitstatus_to_exitcode(status)
                if not sent_quit or code:
                    raise RuntimeError(f"viewer exited with {code} before a successful render and quit: {output[-800:]!r}")
                return
        stage = "quit" if sent_quit else "render"
        raise RuntimeError(f"viewer timed out waiting for {stage}: {output[-800:]!r}")
    finally:
        if not finished:
            try:
                os.kill(pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            os.waitpid(pid, 0)
        os.close(fd)


def check(archive):
    digest, name = archive.with_name(archive.name + ".sha256").read_text().split()
    sha256 = hashlib.sha256()
    with archive.open("rb") as stream:
        for data in iter(lambda: stream.read(1 << 20), b""):
            sha256.update(data)
    if name != archive.name or digest != sha256.hexdigest():
        raise ValueError("archive checksum mismatch")

    with tempfile.TemporaryDirectory(prefix="mcat-smoke-") as tmp:
        work = Path(tmp)
        with tarfile.open(archive, "r:gz") as bundle:
            members = bundle.getmembers()
            if sorted(m.name for m in members) != ["INSTALL.md", "mcat"] or any(not m.isfile() for m in members):
                raise ValueError("archive must contain only mcat and INSTALL.md")
            bundle.extractall(work, members=members)
        binary = work / "mcat"
        if not os.access(binary, os.X_OK):
            raise ValueError("packaged binary is not executable")
        blank = work / "empty-path"
        blank.mkdir()
        home = work / "home"
        home.mkdir()
        env = {"PATH": str(blank), "HOME": str(home), "XDG_CONFIG_HOME": str(home),
               "TERM": "xterm-256color", "COLORTERM": "truecolor", "LANG": "C.UTF-8"}
        version = subprocess.check_output([binary, "--version"], env=env, cwd=work, timeout=5, text=True).strip()
        name, number = version.split()
        if name != "mcat" or not archive.name.startswith(f"mcat-{number}-"):
            raise ValueError(f"unexpected packaged version {version!r}")
        help_text = subprocess.check_output([binary, "--help"], env=env, cwd=work, timeout=5)
        if b"mcat" not in help_text or b"--config" not in help_text:
            raise ValueError("packaged help is missing mcat usage")
        sample = work / "sample.md"
        sample.write_bytes(b"# Package smoke\n\n" + MARKER + b"\n")
        viewer_session(binary, sample, env)
        print(f"{version}: checksum, executable, help, render and quit passed without Go")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    args = parser.parse_args()
    try:
        check(args.archive.resolve())
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError, tarfile.TarError) as exc:
        parser.exit(1, f"package smoke failed: {exc}\n")


if __name__ == "__main__":
    main()
