#!/usr/bin/env python3
"""Run mark v1 and v2 side by side in a pseudo-terminal and compare what they cost end to end.

Each binary gets the same terminal size and the same keystrokes. The script measures the CPU time the
process used (user + system, including Bubble Tea's screen renderer), the bytes it wrote to the terminal,
and how long it took to draw the first screen. Runs alternate between the binaries, so both see the same
machine conditions.

    go build -C v1 -o ../mark . && go build -C v2 -o ../mark2 .
    python3 tools/compare.py ./mark ./mark2 testdata/edge-cases/stress-long.md

Standard library only. Linux and macOS.
"""
import argparse
import fcntl
import os
import pty
import select
import signal
import statistics
import struct
import sys
import termios
import time

DOWN, ESC, ENTER = "\x1b[B", "\x1b", "\r"

# Queries a terminal answers, and the answers: mark v1 waits for the background colour at start-up,
# Bubble Tea v2 asks without waiting. A real terminal answers within milliseconds.
ANSWERS = {
    b"\x1b]11;?": b"\x1b]11;rgb:1c1c/1c1c/1c1c\x1b\\",  # background colour: dark
    b"\x1b[6n": b"\x1b[1;1R",  # cursor position
    b"\x1b[c": b"\x1b[?62;22c",  # primary device attributes
}

# name: (keys typed, what they exercise)
SCENARIOS = {
    "scroll": (["3"] + ["j"] * 300, "300 single-line scrolls in the document"),
    "pages": (["3"] + [" "] * 30 + ["g"] * 30, "60 page jumps"),
    "themes": (["t"] + [DOWN] * 40 + [ESC], "40 steps in the theme picker, then esc"),
    "links": (["o"] + [DOWN] * 40 + [ESC], "40 steps in the link list overlay"),
    "help": (["?"] * 60, "the help overlay opened and closed 30 times"),
}


def run(binary, target, keys, cols, rows, gap):
    pid, fd = pty.fork()
    if pid == 0:  # child: size the terminal before mark starts, then become mark
        fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
        os.environ.update(TERM="xterm-256color", COLORTERM="truecolor")
        os.execv(binary, [binary, target])

    written = 0
    seen = b""

    def drain(seconds, until=None):
        nonlocal written, seen
        end = time.monotonic() + seconds
        while (left := end - time.monotonic()) > 0:
            ready, _, _ = select.select([fd], [], [], left)
            if not ready:
                return False
            try:
                data = os.read(fd, 1 << 16)
            except OSError:
                return False
            if not data:
                return False
            written += len(data)
            for query, answer in ANSWERS.items():
                for _ in range(data.count(query)):
                    os.write(fd, answer)
            if until is not None:
                seen += data
                if until in seen:
                    return True
                seen = seen[-len(until):]  # keep enough to match across reads
        return False

    start = time.monotonic()
    first = None
    if drain(5, until=os.path.basename(target).encode()):
        first = time.monotonic() - start
    drain(0.5)  # let the first screen settle
    written = 0
    for k in keys:
        os.write(fd, k.encode())
        drain(gap)
    drain(0.5)
    os.write(fd, b"q")
    quit_by = time.monotonic() + 3
    while True:
        drain(0.1)
        done, _, usage = os.wait4(pid, os.WNOHANG)
        if done:
            break
        if time.monotonic() > quit_by:  # didn't quit: stop it, and say so
            os.kill(pid, signal.SIGKILL)
            _, _, usage = os.wait4(pid, 0)
            first = None
            print(f"  {os.path.basename(binary)} did not quit on q; killed", file=sys.stderr)
            break
    os.close(fd)
    return usage.ru_utime + usage.ru_stime, written, first


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("v1")
    ap.add_argument("v2")
    ap.add_argument("target", help="file or directory to open")
    ap.add_argument("--runs", type=int, default=3)
    ap.add_argument("--size", default="140x40", help="terminal COLSxROWS")
    ap.add_argument("--gap", type=float, default=0.012, help="seconds between keystrokes")
    a = ap.parse_args()
    cols, rows = map(int, a.size.split("x"))

    print(f"{a.target} in a {cols}x{rows} terminal, {a.runs} runs each, alternating\n")
    print(f"{'scenario':<8} {'':<4} {'CPU ms':>8} {'per key':>9} {'KB out':>8} {'first frame':>12}")
    for name, (keys, what) in SCENARIOS.items():
        res = {"v1": [], "v2": []}
        for _ in range(a.runs):
            for v, binary in (("v1", a.v1), ("v2", a.v2)):
                print(f"  {name} {v}", file=sys.stderr, flush=True)
                res[v].append(run(binary, a.target, keys, cols, rows, a.gap))
        for v in ("v1", "v2"):
            cpu = statistics.median(r[0] for r in res[v]) * 1000
            out = statistics.median(r[1] for r in res[v]) / 1024
            firsts = [r[2] for r in res[v] if r[2] is not None]
            first = f"{statistics.median(firsts) * 1000:.0f} ms" if firsts else "?"
            print(f"{name if v == 'v1' else '':<8} {v:<4} {cpu:8.0f} {cpu / len(keys):7.2f}ms {out:8.0f} {first:>12}")
        print(f"{'':<13}{what}")


if __name__ == "__main__":
    main()
