import fcntl
import os
import pty
import select
import struct
import sys
import termios
import time


def set_winsize(fd, rows, cols):
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))


def read_until(fd, needle, timeout):
    deadline = time.time() + timeout
    data = b""

    while time.time() < deadline:
        ready, _, _ = select.select([fd], [], [], max(deadline - time.time(), 0))
        if not ready:
            continue

        try:
            chunk = os.read(fd, 4096)
        except OSError:
            break

        if not chunk:
            break

        data += chunk
        if needle in data:
            return data, True

    return data, False


def fail(stage, transcript):
    sys.stderr.write("failed at: %s\n" % stage)
    sys.stderr.write("transcript: %r\n" % transcript)
    sys.exit(1)


def main():
    key, user, address = sys.argv[1], sys.argv[2], sys.argv[3]

    pid, fd = pty.fork()
    if pid == 0:
        os.environ["TERM"] = "xterm"
        os.execvp(
            "ssh",
            [
                "ssh",
                "-i", key,
                "-o", "StrictHostKeyChecking=no",
                "-o", "UserKnownHostsFile=/dev/null",
                "-o", "BatchMode=yes",
                "-o", "ConnectTimeout=5",
                "-o", "LogLevel=ERROR",
                "%s@%s" % (user, address),
            ],
        )

    set_winsize(fd, 24, 80)

    transcript, ok = read_until(fd, b"$", 15)
    if not ok:
        fail("waiting for a shell prompt", transcript)

    os.write(fd, b"stty size\n")
    transcript, ok = read_until(fd, b"24 80", 10)
    if not ok:
        fail("initial stty size", transcript)

    set_winsize(fd, 50, 100)

    os.write(fd, b"stty size\n")
    transcript, ok = read_until(fd, b"50 100", 10)
    if not ok:
        fail("stty size after the resize", transcript)

    os.write(fd, b"exit\n")
    os.waitpid(pid, 0)
    sys.exit(0)


main()
