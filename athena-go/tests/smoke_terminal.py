"""Bounded PTY process helper for the isolated Docker smoke."""
import contextlib
import errno
import fcntl
import os
import pty
import select
import signal
import struct
import termios
import time

class Terminal:
    def __init__(self, args, workdir, env):
        self.pid, self.fd = pty.fork()
        if self.pid == 0:
            os.chdir(workdir)
            os.execvpe(args[0], args, env)
        fcntl.ioctl(self.fd, termios.TIOCSWINSZ, struct.pack('HHHH', 24, 80, 0, 0))
        self.buffer = b''
    def wait(self, marker):
        mark = marker.encode()
        end = time.monotonic()+15
        while mark not in self.buffer:
            remaining = end-time.monotonic()
            if remaining <= 0:
                raise RuntimeError(f'PTY did not receive {marker!r}')
            readable, _, _ = select.select([self.fd], [], [], remaining)
            if not readable:
                raise RuntimeError(f'PTY did not receive {marker!r}')
            try:
                chunk = os.read(self.fd, 4096)
            except OSError as exc:
                if exc.errno != errno.EIO:
                    raise
                chunk = b''
            if not chunk:
                raise RuntimeError(f'PTY closed unexpectedly while waiting for {marker!r}')
            self.buffer += chunk
        before, self.buffer = self.buffer.split(mark, 1)
        return before.decode('utf-8', errors='replace')
    def send(self, line):
        os.write(self.fd, line.encode()+b'\r')
    def finish(self):
        deadline = time.monotonic()+15
        while time.monotonic()<deadline:
            who, state = os.waitpid(self.pid, os.WNOHANG)
            if who:
                self.pid = 0
                os.close(self.fd)
                return os.waitstatus_to_exitcode(state)
            time.sleep(.04)
        raise RuntimeError('PTY child did not finish')
    def __enter__(self):
        return self
    def __exit__(self, *unused):
        if not self.pid:
            return
        # Close the master before waiting: on macOS an exiting PTY child can
        # remain blocked while the parent keeps the master open.
        os.close(self.fd)
        for sig in (signal.SIGTERM, signal.SIGKILL):
            with contextlib.suppress(ProcessLookupError):
                os.kill(self.pid, sig)
            deadline = time.monotonic() + 2
            while time.monotonic() < deadline:
                who, _ = os.waitpid(self.pid, os.WNOHANG)
                if who:
                    self.pid = 0
                    return
                time.sleep(.04)
        raise RuntimeError("PTY child did not terminate after closing the master")
