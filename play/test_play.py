import argparse
import subprocess
import unittest
from unittest.mock import patch, Mock

import pymgrid_play as play

HOST = "192.168.1.20"
START = ["--client", "moonlight", "start", HOST, "EA SPORTS FC"]


class PlayTests(unittest.TestCase):
    def test_addresses(self):
        for host in (HOST, "100.65.2.1", "10.0.0.1", "172.16.4.2"):
            self.assertEqual(play.host_address(host), host)
        for host in ("8.8.8.8", "127.0.0.1", "--help", "192.168.1.2:123"):
            self.assertRaises(argparse.ArgumentTypeError, play.host_address, host)

    def test_invalid_apps(self):
        for name in (" ", "--quit-after", "game\nextra"):
            self.assertRaises(argparse.ArgumentTypeError, play.app_name, name)

    def test_profiles(self):
        self.assertEqual(play.choose([4] * 5), 2)
        self.assertEqual(play.choose([27] * 5), 1)
        self.assertEqual(play.choose([4, 4, 4, 4, 90]), 0)
        self.assertEqual(play.choose([None] * 5), 0)

    @patch.object(play.subprocess, "run")
    def test_pair_list(self, run):
        run.return_value.returncode = 7
        for action in ("pair", "list"):
            self.assertEqual(play.main(["--client", "moonlight", action, HOST]), 7)
            run.assert_called_with(["moonlight", action, HOST])

    @patch.object(play.subprocess, "Popen")
    def test_launch(self, launch):
        launch.return_value.wait.return_value = 0
        self.assertEqual(play.main(START + ["--quality", "balanced"]), 0)
        launch.assert_called_once_with(["moonlight", "stream", HOST, "EA SPORTS FC",
                                       "--720", "--fps", "60", "--bitrate", "10000",
                                       "--performance-overlay", "--no-quit-after"])
        launch.return_value.terminate.assert_not_called()

    @patch.object(play.time, "monotonic", side_effect=[0, 0, 60])
    @patch.object(play.subprocess, "Popen")
    def test_limit(self, launch, clock):
        proc = launch.return_value
        proc.poll.return_value = None
        proc.wait.side_effect = [subprocess.TimeoutExpired("moonlight", 3), 0]
        self.assertEqual(play.main(START + ["--quality", "low", "--minutes", "1"]), 0)
        proc.terminate.assert_called_once()
        proc.kill.assert_called_once()

    @patch.object(play.time, "sleep")
    @patch.object(play, "probe", return_value=85)
    @patch.object(play.subprocess, "Popen")
    def test_sustained_delay_reconnect(self, launch, probe, sleep):
        first, second = Mock(), Mock()
        launch.side_effect = [first, second]
        first.wait.side_effect = [subprocess.TimeoutExpired("moonlight", 5)] * 10 + [0]
        first.poll.return_value = None
        second.wait.return_value = 0
        self.assertEqual(play.main(START + ["--quality", "high", "--adapt"]), 0)
        self.assertEqual(probe.call_count, 10)
        first.terminate.assert_called_once()
        self.assertIn("--720", launch.call_args.args[0])
        self.assertIn("10000", launch.call_args.args[0])

    @patch.object(play.subprocess, "Popen")
    def test_interrupt(self, launch):
        proc = launch.return_value
        proc.wait.side_effect = [KeyboardInterrupt(), 0]
        proc.poll.return_value = None
        self.assertEqual(play.main(START + ["--quality", "low"]), 130)
        proc.terminate.assert_called_once()


if __name__ == "__main__":
    unittest.main()
