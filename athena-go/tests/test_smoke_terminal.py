import os
import pathlib
import sys
import time
import unittest

from smoke_terminal import Terminal


class SmokeTerminalTest(unittest.TestCase):
    def test_cleanup_reaps_child_that_ignores_term(self):
        program = (
            "import signal;"
            "signal.signal(signal.SIGTERM, signal.SIG_IGN);"
            "signal.signal(signal.SIGHUP, signal.SIG_IGN);"
            "print('ready', flush=True);"
            "signal.pause()"
        )
        term = Terminal([sys.executable, "-c", program], pathlib.Path.cwd(), os.environ)
        started = time.monotonic()
        with term:
            term.wait("ready")
        self.assertEqual(term.pid, 0)
        self.assertLess(time.monotonic() - started, 8)


if __name__ == "__main__":
    unittest.main()
